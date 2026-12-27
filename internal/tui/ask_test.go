package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// fakeTool answers with what answer returns for a request.
type fakeTool struct {
	ready  error
	answer func(request string) (string, error)
	asked  []string
	last   assist.Question
}

func (f *fakeTool) Name() string             { return "Claude" }
func (f *fakeTool) Company() string          { return "Anthropic" }
func (f *fakeTool) Ready() error             { return f.ready }
func (f *fakeTool) Models() []assist.Choice  { return assist.Claude{}.Models() }
func (f *fakeTool) Efforts() []assist.Choice { return assist.Claude{}.Efforts() }
func (f *fakeTool) Ask(_ context.Context, q assist.Question) ([]byte, error) {
	f.asked = append(f.asked, q.Request)
	f.last = q
	out, err := f.answer(q.Request)
	return []byte(out), err
}

// plan is an answer that changes the tasks named, whose short ids it finds
// in the request as Claude would.
func plan(t *testing.T, summary string, changes map[string]map[string]any) func(string) (string, error) {
	return func(request string) (string, error) {
		ids := map[string]string{}
		for _, l := range strings.Split(request, "\n") {
			var row struct{ ID, Title string }
			if json.Unmarshal([]byte(l), &row) == nil && row.ID != "" {
				ids[row.Title] = row.ID
			}
		}
		list := []any{}
		for title, c := range changes {
			if ids[title] == "" {
				t.Errorf("%q wasn't in the request:\n%s", title, request)
			}
			c["id"] = ids[title]
			list = append(list, c)
		}
		out, _ := json.Marshal(map[string]any{"summary": summary, "changes": list})
		return string(out), nil
	}
}

func askHarness(t *testing.T, encrypted bool, tool *fakeTool) *harness {
	t.Helper()
	return newHarnessWith(t, encrypted, fakeserver.Options{}, Options{Assistant: tool, AssistantOn: true})
}

func TestAskClaude(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		tool := &fakeTool{answer: plan(t, "Your afternoon is full now.", map[string]map[string]any{
			"Buy milk":         {"due_time": "13:00", "minutes": 20},
			"Pay rent":         {"due_date": "2026-12-02", "due_time": "12:00", "reason": "it is overdue"},
			"Water the plants": {"due_time": "15:00"},
			"Read chapter 3":   {"evening": false, "add_labels": []string{"errands"}},
		})}
		h := askHarness(t, encrypted, tool)
		minutes := func() string { return fmt.Sprint(h.serverTask("Buy milk")["estimate_minutes"]) }
		h.key("I", "n", "fill noon to 5pm", "enter")
		if len(tool.asked) != 1 || !strings.Contains(tool.asked[0], "the request:\nfill noon to 5pm") || strings.Contains(tool.asked[0], "Dates, budget") {
			t.Fatalf("encrypted=%v: asked %q", encrypted, tool.asked)
		}
		s := h.screen()
		for _, want := range []string{"Your afternoon is full now.", "no time → 13:00", "◷ 20m", "it is overdue", "↻ repeats", "+ @errands", "make 3 changes"} {
			if !strings.Contains(s, want) {
				t.Fatalf("encrypted=%v: the plan lacks %q:\n%s", encrypted, want, s)
			}
		}
		if minutes() != "15" {
			t.Fatal("something changed before it was agreed to")
		}

		// Pay rent is first, by its time: leave it out.
		h.key("space", "enter")
		if m := h.model(); m.mode != modeNormal || !strings.Contains(h.screen(), "Made Claude’s changes to 2 tasks") {
			t.Errorf("encrypted=%v:\n%s", encrypted, h.screen())
		}
		milk := func() string { return dueDate(h.serverTask("Buy milk")) + " " + dueTime(h.serverTask("Buy milk")) }
		if milk() != "2026-12-02 13:00" || minutes() != "20" {
			t.Errorf("encrypted=%v: Buy milk is %s, %v", encrypted, milk(), h.serverTask("Buy milk"))
		}
		if b := h.serverTask("Read chapter 3"); b["evening"] != false || h.labelsOf("Read chapter 3") != "errands" {
			t.Errorf("encrypted=%v: Read chapter 3 is %v", encrypted, b)
		}
		if d := dueDate(h.serverTask("Pay rent")); d != "2026-11-30" {
			t.Errorf("encrypted=%v: what was left out moved to %s", encrypted, d)
		}
		// A repeating task only changes when it is checked by hand.
		if got := dueTime(h.serverTask("Water the plants")); got != "" {
			t.Errorf("encrypted=%v: the repeating task moved to %s", encrypted, got)
		}

		h.key("ctrl+z")
		if milk() != "2026-12-02 " || minutes() != "15" || h.serverTask("Read chapter 3")["evening"] != true {
			t.Errorf("encrypted=%v: one undo left %s", encrypted, milk())
		}
		h.key("ctrl+y")
		if milk() != "2026-12-02 13:00" {
			t.Errorf("encrypted=%v: redo left %s", encrypted, milk())
		}
	}
}

// setting presses enter on a row of the settings, found by its name.
func (h *harness) setting(name string) {
	h.t.Helper()
	if h.model().mode != modeSettings {
		h.key(",")
	}
	row := slices.IndexFunc(settingRows(), func(s setting) bool { return s.name == name })
	if row < 0 {
		h.t.Fatalf("no setting is called %q", name)
	}
	for h.model().settingSel > row {
		h.key("up")
	}
	for h.model().settingSel < row {
		h.key("down")
	}
	h.key("enter")
}

func TestAskNeedsConsent(t *testing.T) {
	tool := &fakeTool{answer: plan(t, "", nil)}
	saved := map[string]any{}
	h := newHarnessWith(t, true, fakeserver.Options{}, Options{Assistant: tool,
		SaveSetting: func(k string, v any) error { saved[k] = v; return nil }})
	h.key("I")
	s := h.screen()
	for _, want := range []string{"Ask Claude about your tasks?", "Anthropic", "Notes are never sent", "end-to-end encrypted"} {
		if !strings.Contains(strings.Join(strings.Fields(s), " "), want) {
			t.Errorf("the question lacks %q:\n%s", want, s)
		}
	}
	h.key("esc")
	if h.model().mode != modeNormal || h.model().ask.on || len(saved) != 0 || len(h.srv.Notes()) != 0 {
		t.Fatal("esc agreed to it")
	}
	h.key("I", "enter")
	if h.model().mode != modePrompts || saved["assistant"] != "claude" || len(tool.asked) != 0 {
		t.Errorf("after agreeing: %v, saved %v", h.model().mode, saved)
	}
	// The settings turn it off again.
	h.key("esc")
	h.setting("Ask Claude")
	if h.model().ask.on || saved["assistant"] != "off" {
		t.Errorf("not turned off: %v\n%s", saved, h.screen())
	}

	tool.ready = errors.New("Claude Code isn't installed here")
	h.key("esc", "I")
	if h.model().mode != modeNormal || !strings.Contains(h.screen(), "isn't installed") {
		t.Errorf("without the command:\n%s", h.screen())
	}
	// The settings say so too, and it stays off.
	h.send(clearStatusMsg{seq: h.model().statusSeq})
	h.setting("Ask Claude")
	if h.model().mode != modeSettings || h.model().ask.on || !strings.Contains(h.screen(), "isn't installed") {
		t.Errorf("without the command, in the settings:\n%s", h.screen())
	}
}

// Another key for asking opens the prompts, and closes them too.
func TestAskOtherKey(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Assistant: &fakeTool{}, AssistantOn: true,
		Keys: map[string][]string{"ask": {"b"}}})
	h.key("I")
	if h.model().mode != modeNormal {
		t.Error("I still asks")
	}
	h.key("b")
	if h.model().mode != modePrompts {
		t.Fatalf("b didn't ask:\n%s", h.screen())
	}
	h.key("b")
	if h.model().mode != modeNormal {
		t.Error("b didn't close the prompts")
	}
}

// The settings choose the model and the effort of the next question.
func TestAskModelAndEffort(t *testing.T) {
	tool := &fakeTool{answer: plan(t, "", nil)}
	saved, broken := map[string]any{}, false
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Assistant: tool, AssistantOn: true, AssistantEffort: "high",
		SaveSetting: func(k string, v any) error {
			if broken {
				return errors.New("disk full")
			}
			saved[k] = v
			return nil
		}})
	ask := func(model, effort string) {
		t.Helper()
		h.key("esc", "I", "n", "plan", "enter")
		if tool.last.Model != model || tool.last.Effort != effort {
			t.Errorf("asked with %q, %q; want %q, %q", tool.last.Model, tool.last.Effort, model, effort)
		}
		h.key("esc")
	}
	ask("", "high") // as the config file has it

	h.setting("Claude model")
	if s := h.screen(); !strings.Contains(s, "default") || !strings.Contains(s, "sonnet") || !strings.Contains(s, "opus") {
		t.Errorf("the models:\n%s", s)
	}
	h.key("son", "enter")
	if h.model().mode != modeSettings || saved["assistant_model"] != "sonnet" || !strings.Contains(h.screen(), "sonnet") {
		t.Errorf("saved %v:\n%s", saved, h.screen())
	}
	h.setting("Claude effort")
	h.key("up", "enter") // from high, the one in use
	ask("sonnet", "medium")

	// A full name, but nothing that isn't one.
	h.setting("Claude model")
	h.key("claude-opus-5-6", "enter")
	h.setting("Claude model")
	h.key("--dangerous", "enter")
	if h.model().mode != modePickModel || saved["assistant_model"] != "claude-opus-5-6" {
		t.Errorf("an option was taken for a model: %v", saved)
	}
	h.key("esc")
	h.setting("Claude effort")
	h.key("lots", "enter")
	if h.model().mode != modePickEffort || saved["assistant_effort"] != "medium" {
		t.Errorf("an unknown effort was taken: %v", saved)
	}
	h.key("esc")
	ask("claude-opus-5-6", "medium")

	// The default again is an empty setting.
	h.setting("Claude model")
	h.key("default", "enter")
	if saved["assistant_model"] != "" {
		t.Errorf("the default: %v", saved)
	}
	broken = true
	h.setting("Claude effort")
	h.key("max", "enter")
	if !strings.Contains(h.screen(), "couldn't be saved: disk full") {
		t.Errorf("a failed save:\n%s", h.screen())
	}
	ask("", "max")
}

func TestFavoritePrompts(t *testing.T) {
	tool := &fakeTool{answer: plan(t, "Nothing to move.", nil)}
	h := askHarness(t, true, tool)

	// Written over two lines and saved from the editor.
	h.key("I", "enter", "fill my day")
	h.send(tea.PasteMsg{Content: "\nonly p1 tasks"})
	h.send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if s := h.screen(); !strings.Contains(s, "Save the prompt as  fill my day") {
		t.Fatalf("no name offered:\n%s", s)
	}
	h.key(" daily", "enter")
	if n := h.srv.Notes()["otclip prompts"]; !strings.Contains(n, "## fill my day daily\n\nfill my day\nonly p1 tasks\n") {
		t.Fatalf("the note is %q", n)
	}
	if len(tool.asked) != 0 || h.model().mode != modePrompt {
		t.Fatal("saving asked the question")
	}

	// From the list, enter asks it at once.
	h.key("esc", "esc", "I")
	if s := h.screen(); !strings.Contains(s, "fill my day daily") {
		t.Fatalf("the favorite isn't listed:\n%s", s)
	}
	h.key("enter")
	if len(tool.asked) != 1 || !strings.HasSuffix(tool.asked[0], "fill my day\nonly p1 tasks\n") {
		t.Fatalf("asked %q", tool.asked)
	}
	if s := h.screen(); !strings.Contains(s, "Nothing to move.") || !strings.Contains(s, "no changes suggested") {
		t.Errorf("an empty plan:\n%s", s)
	}

	// Edited from the plan and saved under its name, it is replaced.
	h.key("e", " please")
	h.send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	h.key("enter")
	if ps := h.model().ask.prompts; len(ps) != 1 || ps[0].Text != "fill my day\nonly p1 tasks please" {
		t.Errorf("prompts %q", ps)
	}

	h.key("esc", "delete", "n")
	if len(h.model().ask.prompts) != 1 {
		t.Fatal("deleted without a yes")
	}
	h.key("delete", "y")
	if len(h.model().ask.prompts) != 0 || strings.Contains(h.srv.Notes()["otclip prompts"], "daily") {
		t.Errorf("not deleted:\n%s", h.screen())
	}
}

func TestAskFailsAndStops(t *testing.T) {
	tool := &fakeTool{answer: func(string) (string, error) { return "", errors.New("Claude answered: Please run /login") }}
	h := askHarness(t, false, tool)
	h.key("I", "n", "plan", "enter")
	if s := h.screen(); h.model().mode != modePrompt || !strings.Contains(s, "Please run /login") || h.model().notes.Value() != "plan" {
		t.Fatalf("after a failure:\n%s", s)
	}

	// esc while it waits: back to the prompt, and the answer is ignored.
	tool.answer = plan(t, "late", map[string]map[string]any{"Buy milk": {"priority": 1}})
	m, cmd := h.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	h.m = m
	if s := h.screen(); !strings.Contains(s, "Claude is looking at") || !strings.Contains(s, "stop") {
		t.Errorf("while waiting:\n%s", s)
	}
	h.send(spinner.TickMsg{})
	h.key("esc")
	if h.model().mode != modePrompt {
		t.Fatal("esc didn't stop it")
	}
	h.drain(cmd)
	if h.model().mode != modePrompt || strings.Contains(h.screen(), "late") {
		t.Errorf("a stopped question answered:\n%s", h.screen())
	}
}

func TestAskAboutMarkedTasks(t *testing.T) {
	tool := &fakeTool{answer: plan(t, "ok", map[string]map[string]any{"Buy milk": {"due_date": "2026-12-04"}})}
	h := askHarness(t, false, tool)
	h.mark("Buy milk", "Pay rent")
	h.key("I", "n", "later", "enter")
	if n := strings.Count(tool.asked[0], `"title":`); n != 2 {
		t.Errorf("%d tasks sent, want the 2 marked", n)
	}
	h.key("enter")
	if d := dueDate(h.serverTask("Buy milk")); d != "2026-12-04" {
		t.Errorf("Buy milk is due %s", d)
	}
	if h.marked() != 0 {
		t.Error("the marks stayed")
	}
}

// What a suggestion can't do is left out of the plan, and said.
func TestPlanLeavesOutWhatCannotBeDone(t *testing.T) {
	tool := &fakeTool{answer: plan(t, "ok", map[string]map[string]any{
		"Water the plants": {"due_date": "none"},                // a series needs a date
		"Book flights":     {"project": "Work"},                 // a subtask stays with its parent
		"Buy milk":         {"priority": 9},                     // no such priority
		"Pay rent":         {"due_date": "none", "priority": 1}, // it is p1 already
		"Standup notes":    {"priority": 4},                     // it is already like that
	})}
	h := askHarness(t, false, tool)
	h.key("I", "n", "x", "enter")
	rows := h.model().ask.rows
	if len(rows) != 1 || rows[0].task.Title != "Pay rent" || rows[0].when != "Nov 30 → no date" || rows[0].other != "" {
		t.Errorf("rows %+v", rows)
	}
	if s := h.screen(); !strings.Contains(s, "3 suggestions left out") {
		t.Errorf("not said:\n%s", s)
	}
	h.key("enter")
	if h.serverTask("Pay rent")["due"] != nil {
		t.Error("the date wasn't cleared")
	}
	h.key("ctrl+z")
	if d := dueDate(h.serverTask("Pay rent")); d != "2026-11-30" {
		t.Errorf("undo put back %q", d)
	}
}
