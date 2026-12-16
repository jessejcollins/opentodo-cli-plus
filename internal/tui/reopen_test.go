package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// newChecklist is a harness on Upcoming with “Weekly review” (every week, due
// Dec 5) given three subtasks: two completed, of which one repeats by itself.
func newChecklist(t *testing.T, encrypted bool, opt fakeserver.Options) *harness {
	t.Helper()
	h := newHarnessWith(t, encrypted, opt, Options{})
	h.key("tab")
	h.selectTask("Weekly review")
	for _, sub := range []string{"Empty the inbox", "Plan the week", "Water the desk plant"} {
		h.key("a", sub, "enter")
		h.selectTask("Weekly review")
	}
	for _, sub := range []string{"Empty the inbox", "Water the desk plant"} {
		id, _ := h.srv.TaskByTitle(sub)
		h.srv.SetTaskField(id, "completed_at", float64(now.UnixMilli()))
	}
	id, _ := h.srv.TaskByTitle("Water the desk plant")
	h.srv.SetTaskField(id, "recurrence", "every day")
	h.key("ctrl+r")
	h.selectTask("Weekly review")
	return h
}

func (h *harness) done(title string) bool { return h.serverTask(title)["completed_at"] != nil }

func TestReopenSubtasksSetting(t *testing.T) {
	h := newChecklist(t, true, fakeserver.Options{})
	on := func() bool { return h.serverTask("Weekly review")["reopen_subtasks"] == true }
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "On repeat subtasks stay done   o reopens them each time") {
		t.Errorf("the details, off:\n%s", s)
	}
	h.key("o")
	if s := h.screen(); !on() || !strings.Contains(s, "On repeat subtasks reopen   o leaves them done") ||
		!strings.Contains(s, "Subtasks of “Weekly review” reopen each time it repeats") {
		t.Errorf("after o (%v):\n%s", on(), s)
	}
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "2/3 ↻") {
		t.Errorf("the row doesn't show it:\n%s", s)
	}
	h.key("right")
	if s := h.screen(); !strings.Contains(s, "Subtasks of “Weekly review” · reopen when it repeats") {
		t.Errorf("the subtasks don't show it:\n%s", s)
	}
	h.key("left", "?")
	if s := h.screen(); !strings.Contains(s, "o  don't reopen") {
		t.Errorf("? doesn't say what o does:\n%s", s)
	}
	h.key("?", "ctrl+z")
	if on() || strings.Contains(h.screen(), "2/3 ↻") {
		t.Errorf("undo left it on:\n%s", h.screen())
	}
	h.key("ctrl+y")
	if !on() {
		t.Error("redo didn't turn it on")
	}
	h.key("o")
	if s := h.screen(); on() || !strings.Contains(s, "stay done when it repeats") {
		t.Errorf("o again (%v):\n%s", on(), s)
	}
}

func TestReopenSubtasksNeedsARepeatAndSubtasks(t *testing.T) {
	h := newHarness(t, false)
	writes := len(h.srv.Writes)
	for title, want := range map[string]string{"Buy milk": "doesn't repeat", "Standup notes": "has no subtasks to reopen"} {
		h.selectTask(title)
		h.key("o")
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("%s: no %q:\n%s", title, want, s)
		}
	}
	id, _ := h.srv.TaskByTitle("Water the plants")
	h.srv.SetTaskField(id, "habit", true)
	h.key("ctrl+r")
	h.selectTask("Water the plants")
	h.key("o")
	if s := h.screen(); !strings.Contains(s, "is a habit") {
		t.Errorf("a habit:\n%s", s)
	}
	if len(h.srv.Writes) != writes {
		t.Errorf("%d writes", len(h.srv.Writes)-writes)
	}
}

func TestReopenSubtasksOnAnOldServer(t *testing.T) {
	h := newChecklist(t, false, fakeserver.Options{Old: true})
	h.key("o")
	if s := h.screen(); !strings.Contains(s, "needs OpenTodo 1.21.1 or newer") || strings.Contains(s, "2/3 ↻") {
		t.Errorf("an old server:\n%s", s)
	}
}

// Completing a checklist opens its subtasks for the next time, and one undo
// takes back all of it.
func TestCompletingAChecklist(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newChecklist(t, encrypted, fakeserver.Options{})
		seriesID, _ := h.srv.TaskByTitle("Weekly review")
		h.srv.SetTaskField(seriesID, "deadline", "2026-12-06")
		state := func() string {
			out := dueDate(h.srv.Task(seriesID))
			for _, sub := range []string{"Empty the inbox", "Plan the week", "Water the desk plant"} {
				if h.done(sub) {
					out += " x"
				} else {
					out += " -"
				}
			}
			return out
		}
		h.key("o", "c")
		if got := state(); got != "2026-12-12 - - x" {
			t.Fatalf("encrypted=%v: completed: %s", encrypted, got)
		}
		if s := h.screen(); !strings.Contains(s, "1 subtask open again") {
			t.Errorf("the message:\n%s", s)
		}
		h.key("ctrl+z")
		if got := state(); got != "2026-12-05 x - x" || len(h.records("Weekly review")) != 0 {
			t.Errorf("encrypted=%v: undone: %s, %d records", encrypted, got, len(h.records("Weekly review")))
		}
		if d := h.srv.Task(seriesID)["deadline"]; d != "2026-12-06" {
			t.Errorf("undone: deadline %v", d)
		}
		h.key("ctrl+y")
		if got := state(); got != "2026-12-12 - - x" || len(h.records("Weekly review")) != 1 {
			t.Errorf("encrypted=%v: redone: %s, %d records", encrypted, got, len(h.records("Weekly review")))
		}
		// Off, the subtasks are left alone.
		h.key("ctrl+z")
		h.selectTask("Weekly review")
		h.key("o", "c")
		if got := state(); got != "2026-12-12 x - x" {
			t.Errorf("encrypted=%v: completed with it off: %s", encrypted, got)
		}
	}
}

// Completing the last subtask and then its parent, at once, leaves every
// subtask open for the next time: the parent waits for the subtask.
func TestChecklistWaitsForItsLastSubtask(t *testing.T) {
	h := newChecklist(t, false, fakeserver.Options{})
	h.key("o", "right")
	h.selectTask("Plan the week")
	m, last := h.m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if m.(Model).mode != modeConfirmParent {
		t.Fatalf("mode %v", m.(Model).mode)
	}
	m, parent := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	h.m = m
	h.drain(tea.Batch(parent, last)) // the parent's change starts first
	if h.done("Plan the week") || h.done("Empty the inbox") || dueDate(h.serverTask("Weekly review")) != "2026-12-12" {
		t.Errorf("after both: %v, %v, due %s", h.done("Plan the week"), h.done("Empty the inbox"), dueDate(h.serverTask("Weekly review")))
	}
	h.key("ctrl+z")
	if !h.done("Plan the week") || !h.done("Empty the inbox") {
		t.Error("undo didn't complete the subtasks again")
	}
}

func TestChecklistsOfSeveral(t *testing.T) {
	h := newChecklist(t, false, fakeserver.Options{})
	review, _ := h.srv.TaskByTitle("Weekly review")
	plan, _ := h.srv.TaskByTitle("Plan the week")
	if _, err := h.model().st.API.UpdateTask(context.Background(), plan, map[string]any{"due": map[string]any{"date": "2026-12-05"}}); err != nil {
		t.Fatal(err)
	}
	h.key("ctrl+r")
	// Those that can have it get it; the others are left alone.
	h.mark("Weekly review", "Dentist appointment")
	h.key("o")
	if h.srv.Task(review)["reopen_subtasks"] != true || h.serverTask("Dentist appointment")["reopen_subtasks"] != nil {
		t.Errorf("after o: %v, %v", h.srv.Task(review)["reopen_subtasks"], h.serverTask("Dentist appointment")["reopen_subtasks"])
	}
	// The task and its subtask, completed together: the subtask goes first.
	h.key("esc")
	h.mark("Weekly review", "Plan the week")
	h.key("c")
	if h.srv.Task(plan)["completed_at"] != nil || dueDate(h.srv.Task(review)) != "2026-12-12" {
		t.Errorf("completed together: subtask %v, due %s", h.srv.Task(plan)["completed_at"], dueDate(h.srv.Task(review)))
	}
	h.key("ctrl+z")
	if h.srv.Task(plan)["completed_at"] != nil || !h.done("Empty the inbox") || dueDate(h.srv.Task(review)) != "2026-12-05" {
		t.Errorf("undone: %v, %v, due %s", h.srv.Task(plan)["completed_at"], h.done("Empty the inbox"), dueDate(h.srv.Task(review)))
	}
}
