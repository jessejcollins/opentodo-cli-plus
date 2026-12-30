package tui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// clearInput empties the prompt.
func (h *harness) clearInput() {
	for range len([]rune(h.model().input.Value())) {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
}

func TestEditReadsQuickAdd(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		task := func() map[string]any { return h.serverTask("Buy milk") }

		// F2 opens the title; what is typed after it is read as in quick-add,
		// and the line under the prompt shows it.
		h.selectTask("Buy milk")
		h.key("f2")
		if got := h.model().input.Value(); got != "Buy milk" {
			t.Fatalf("encrypted=%v: prompt opens with %q", encrypted, got)
		}
		h.key(" tomorrow p1 @phone #Work ~deep +30m by fri")
		s := h.screen()
		for _, want := range []string{"→ Buy milk", "P1", "@phone", "#Work", "~deep", "+30m", "by Fri Dec 4", "change those too"} {
			if !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: preview lacks %q:\n%s", encrypted, want, s)
			}
		}
		writes := len(h.srv.Writes)
		h.key("enter")
		got := task()
		if got["due"].(map[string]any)["date"] != "2026-12-03" || got["priority"] != float64(1) || got["project_id"] != "p-0002" ||
			got["energy"] != "deep" || got["estimate_minutes"] != float64(30) || got["deadline"] != "2026-12-04" {
			t.Fatalf("encrypted=%v: on the server: %v", encrypted, got)
		}
		if l := h.labelsOf("Buy milk"); l != "errands,phone" {
			t.Errorf("encrypted=%v: labels %q: a typed label is added to the task's own", encrypted, l)
		}
		if encrypted {
			for _, w := range h.srv.Writes[writes:] {
				if strings.Contains(w, "Buy milk") || strings.Contains(w, `"phone"`) {
					t.Errorf("plaintext written: %s", w)
				}
			}
		}
		if s := h.screen(); !strings.Contains(s, "Updated “Buy milk”: Tomorrow, deadline Fri Dec 4, p1, ↯ deep, ◷ 30m, @phone, #Work") {
			t.Errorf("encrypted=%v: confirmation:\n%s", encrypted, s)
		}

		// One ctrl+z puts all of it back.
		h.key("ctrl+z")
		got = task()
		if got["due"].(map[string]any)["date"] != "2026-12-02" || got["priority"] == float64(1) || got["project_id"] != nil ||
			got["energy"] != nil || got["estimate_minutes"] != float64(15) || got["deadline"] != nil {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}
		if l := h.labelsOf("Buy milk"); l != "errands" {
			t.Errorf("encrypted=%v: labels after undo %q", encrypted, l)
		}
	}
}

func TestEditRenamesAndChangesTogether(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Pay rent")
	h.key("f2")
	h.clearInput()
	h.key("Pay the rent p2")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") || !strings.Contains(s, "P2") {
		t.Fatalf("preview:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["priority"]; got != float64(2) {
		t.Fatalf("priority %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "Updated and renamed “Pay the rent”: p2") {
		t.Errorf("confirmation:\n%s", s)
	}

	// With nothing left of the title, the title stays.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("p3")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") {
		t.Errorf("preview of a line with no title:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["priority"]; got != float64(3) {
		t.Fatalf("priority %v", got)
	}
	// Into a project shared with us, the new title is written as that
	// project needs it: in plaintext. Undo encrypts it again, back home.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("Pay the March rent #Family", "enter")
	_, raw := h.srv.TaskByTitle("Pay the March rent")
	if raw == nil || raw["project_id"] != "p-0003" {
		t.Fatalf("after moving to #Family: %v", raw)
	}
	if s := h.srv.Task(raw["id"].(string))["title"]; s != "Pay the March rent" {
		t.Errorf("title in a shared project is %q", s)
	}
	h.key("ctrl+z")
	got := h.serverTask("Pay the rent")
	if got["project_id"] != "p-0001" || h.srv.Task(got["id"].(string))["title"] == "Pay the rent" {
		t.Errorf("after undo: %v, stored title %v", got, h.srv.Task(got["id"].(string))["title"])
	}

	// Nothing typed that differs, or nothing that changes the task, writes nothing.
	writes := len(h.srv.Writes)
	h.selectTask("Pay the rent")
	h.key("f2", "enter", "f2", " p3", "enter")
	if len(h.srv.Writes) != writes {
		t.Errorf("wrote %v", h.srv.Writes[writes:])
	}
	if s := h.screen(); !strings.Contains(s, "Nothing to change in “Pay the rent”") {
		t.Errorf("no word that nothing changed:\n%s", s)
	}

	// A date alone, which quick-add would take for a title, keeps the
	// title too.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("fri")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") {
		t.Errorf("preview of a date alone:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["due"].(map[string]any)["date"]; got != "2026-12-04" {
		t.Fatalf("due %v", got)
	}

}

func TestEditMovesARepeatingTaskAsAWhole(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Water the plants")
	h.key("f2", " fri", "enter")
	got := h.serverTask("Water the plants")
	if got["due"].(map[string]any)["date"] != "2026-12-04" || got["recurrence"] != "every day" {
		t.Fatalf("series: %v", got)
	}
}

func TestEditRepeatsEveryYearOnADate(t *testing.T) {
	h := newHarness(t, true) // today is Wednesday, Dec 2
	h.selectTask("Pay rent")
	old := h.serverTask("Pay rent")["due"]
	h.key("f2", " every 1/1")
	if s := h.screen(); !strings.Contains(s, "every year") || !strings.Contains(s, "Jan 1") {
		t.Errorf("preview:\n%s", s)
	}
	h.key("enter")
	got := h.serverTask("Pay rent")
	due, _ := got["due"].(map[string]any)
	if got["recurrence"] != "every year" || due == nil || due["date"] != "2027-01-01" {
		t.Fatalf("on the server: %v", got)
	}
	h.key("ctrl+z")
	if got := h.serverTask("Pay rent"); got["recurrence"] != nil || !reflect.DeepEqual(got["due"], old) {
		t.Errorf("after undo: %v", got)
	}

	// The rule alone, with the title cleared, does the same.
	h.selectTask("Pay rent")
	h.key("f2")
	h.clearInput()
	h.key("every jan 1", "enter")
	if got := h.serverTask("Pay rent"); got["recurrence"] != "every year" {
		t.Errorf("the rule alone: %v", got)
	}
}

func TestEditSaysWhichRuleIsUnknown(t *testing.T) {
	h := newHarness(t, true)
	h.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	h.selectTask("Pay rent")
	h.key("f2", " every full moon", "enter")
	s := h.screen()
	// Too wide for one line, and all of it is there.
	if got := strings.Join(strings.Fields(s), " "); !strings.Contains(got, `OpenTodo doesn't know this repeat rule: unknown pattern "full"`) {
		t.Errorf("error:\n%s", s)
	}
	if n := len(strings.Split(s, "\n")); n > 30 {
		t.Errorf("the screen is %d lines", n)
	}
	if got := h.serverTask("Pay rent")["recurrence"]; got != nil {
		t.Errorf("recurrence %v", got)
	}
}

func TestWrapError(t *testing.T) {
	if got := wrapError("short", 20); got != "short" {
		t.Errorf("%q", got)
	}
	if got := wrapError("one two three four", 10); got != "one two\n   three four" {
		t.Errorf("%q", got)
	}
	got := strings.Split(wrapError(strings.Repeat("word ", 30), 12), "\n")
	if len(got) != maxErrorLines || !strings.HasSuffix(got[2], "…") {
		t.Errorf("%q", got)
	}
	for i, l := range got {
		if i > 0 {
			l = strings.TrimPrefix(l, "   ")
		}
		if len([]rune(l)) > 12 {
			t.Errorf("line %d is too wide: %q", i, l)
		}
	}
}

// With the title cleared, a date and more change the task and never rename it.
func TestEditWithoutATitleKeepsIt(t *testing.T) {
	h := newHarness(t, true) // today is Wednesday, Dec 2
	id := h.serverTask("Pay rent")["id"].(string)
	edit := func(line string) map[string]any {
		h.t.Helper()
		_, before := h.srv.TaskByTitle("Pay rent")
		if before == nil || before["id"] != id {
			t.Fatalf("before %q: Pay rent is gone", line)
		}
		h.selectTask("Pay rent")
		h.key("f2")
		h.clearInput()
		h.key(line)
		if s := h.screen(); !strings.Contains(s, "→ Pay rent") {
			t.Errorf("%q: preview:\n%s", line, s)
		}
		h.key("enter")
		return h.serverTask("Pay rent")
	}
	if got := edit("1/1 every year"); dueDate(got) != "2027-01-01" || got["recurrence"] != "every year" {
		t.Errorf("1/1 every year: %v", got)
	}
	h.key("ctrl+z")
	if got := edit("by fri"); got["deadline"] != "2026-12-04" {
		t.Errorf("by fri: %v", got)
	}
	if got := edit("fri p2"); dueDate(got) != "2026-12-04" || got["priority"] != float64(2) {
		t.Errorf("fri p2: %v", got)
	}
}

func TestEditTitleThatIsADate(t *testing.T) {
	// Quotes make a date the new title.
	h := newHarness(t, true)
	due := dueDate(h.serverTask("Buy milk"))
	h.selectTask("Buy milk")
	h.key("f2")
	h.clearInput()
	h.key(`"Friday" p2`, "enter")
	got := h.serverTask("Friday")
	if got["priority"] != float64(2) || dueDate(got) != due {
		t.Fatalf("renamed: %v", got)
	}
	// It is still the title when more is typed after it.
	h.selectTask("Friday")
	h.key("f2", " p3", "enter")
	if got := h.serverTask("Friday"); got["priority"] != float64(3) || dueDate(got) != due {
		t.Errorf("p3 after the title: %v", got)
	}
}

// A time after a rule is the task's time, not a part of the rule. Without a
// typed date, the rule says when the task is due.
func TestQuickAddRepeatsAtATime(t *testing.T) {
	h := newHarness(t, true) // today is Wednesday, Dec 2
	h.key("q", "Staff meeting every friday 8am")
	if s := h.screen(); !strings.Contains(s, "→ Staff meeting ") || !strings.Contains(s, " every friday ") || !strings.Contains(s, "Dec 4 08:00") {
		t.Errorf("preview:\n%s", s)
	}
	h.key("enter")
	got := h.serverTask("Staff meeting")
	if due, _ := got["due"].(map[string]any); got["recurrence"] != "every friday" || due["date"] != "2026-12-04" || due["time"] != "08:00" {
		t.Fatalf("created %v\n%s", got, h.screen())
	}
	h.key("gu")
	h.key("q", "Lunch every mon", "enter")
	if got := h.serverTask("Lunch"); dueDate(got) != "2026-12-07" {
		t.Errorf("added in Upcoming: %v", got)
	}
}

// A task that gets a rule keeps its date if the rule falls on it, and moves
// to the rule's next one if not.
func TestEditRuleFitsTheDate(t *testing.T) { // now is Wednesday, Dec 2, 10:00
	for _, c := range []struct{ date, time, typed, want string }{
		{"2026-12-02", "", "every wednesday", ""}, // "": the date and time stay
		{"2026-12-02", "", "every 2 days", ""},
		{"2026-12-02", "", "every friday", "2026-12-04"},
		{"2026-12-02", "", "every friday 8am", "2026-12-04 08:00"},
		{"2026-12-02", "", "every wednesday 8pm", "2026-12-02 20:00"},
		{"2026-12-02", "", "every wednesday 12/5", "2026-12-05"}, // a typed date wins
		{"2026-12-02", "", "every wednesday 12/2", "2026-12-02"},
		{"2026-12-02", "", "every full moon", ""},
		// Overdue since Monday.
		{"2026-11-30", "", "every monday", ""},
		{"2026-11-30", "", "every week", ""},
		{"2026-11-30", "", "every wednesday", "2026-12-02"},
		{"2026-11-30", "", "every wednesday 8am", "2026-12-09 08:00"}, // passed today
		{"2026-11-30", "09:30", "every wednesday", "2026-12-09"},      // the task's own time has
		{"2026-11-30", "09:30", "every wednesday 8pm", "2026-12-02 20:00"},
		// Due later: not before that.
		{"2026-12-12", "", "every friday", "2026-12-18"},
		{"2026-12-12", "09:30", "every weekday", "2026-12-14"},
		// Without a date, the rule's first.
		{"", "", "every wednesday", "2026-12-02"},
		{"", "", "every wednesday 8am", "2026-12-09 08:00"},
	} {
		task := api.Task{Title: "Buy milk"}
		if c.date != "" {
			task.Due = &api.Due{Date: c.date, Time: c.time}
		}
		for _, line := range []string{"Buy milk " + c.typed, c.typed} { // with the title, and cleared
			p := parseEditLocal(nil, task, line, now)
			got, chips := "", 0
			if due := p.draft.Fields.Due; due != nil {
				got = strings.TrimSpace(due.Date + " " + due.Time)
			}
			for _, chip := range p.chips {
				if chip.Kind == "due" {
					chips++
					if !strings.HasPrefix(chip.Text, agenda.DayTitle(p.draft.Fields.Due.Date, now)) {
						t.Errorf("%+v: chip %q", c, chip.Text)
					}
				}
			}
			if got != c.want || chips != min(len(got), 1) {
				t.Errorf("due %s %s, %q: moves to %q (%d dates in the preview), want %q", c.date, c.time, line, got, chips, c.want)
			}
		}
	}

	h := newHarness(t, true)
	h.selectTask("Standup notes") // every weekday at 09:30
	h.key("f2", " every friday")
	if s := h.screen(); !strings.Contains(s, "Fri Dec 4 ") || !strings.Contains(s, " every friday ") {
		t.Errorf("preview:\n%s", s)
	}
	h.key("enter")
	got := h.serverTask("Standup notes")
	if due, _ := got["due"].(map[string]any); got["recurrence"] != "every friday" || due["date"] != "2026-12-04" || due["time"] != "09:30" {
		t.Errorf("on the server: %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "Updated “Standup notes”: Fri Dec 4 at 09:30, every friday") {
		t.Errorf("confirmation:\n%s", s)
	}
	h.key("ctrl+z")
	got = h.serverTask("Standup notes")
	if due, _ := got["due"].(map[string]any); got["recurrence"] != "every weekday" || due["date"] != "2026-12-02" || due["time"] != "09:30" {
		t.Errorf("after undo: %v", got)
	}

	h.selectTask("Buy milk") // due today
	h.key("f2", " every wed", "enter")
	if got := h.serverTask("Buy milk"); got["recurrence"] != "every wednesday" || dueDate(got) != "2026-12-02" {
		t.Errorf("on the server: %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "Updated “Buy milk”: every wednesday") {
		t.Errorf("confirmation:\n%s", s)
	}
}
