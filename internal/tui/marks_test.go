package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// mark marks the tasks named.
func (h *harness) mark(titles ...string) {
	h.t.Helper()
	for _, title := range titles {
		h.selectTask(title)
		h.key("x")
	}
}

func (h *harness) marked() int { return len(h.model().marks.on) }

func TestMarkedTasksChangeTogether(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		due := func(title string) any {
			d, _ := h.serverTask(title)["due"].(map[string]any)
			return d["date"]
		}
		h.mark("Buy milk", "Email Sam about the offsite")
		h.selectTask("Pay rent") // the keys act on the marks, not on this one
		if s := h.screen(); !strings.Contains(s, "● 2 marked") || !strings.Contains(s, "unmark") {
			t.Fatalf("encrypted=%v: the bar doesn't count them:\n%s", encrypted, s)
		}

		// A change in place keeps the marks for the next one.
		h.key("1")
		for _, title := range []string{"Buy milk", "Email Sam about the offsite"} {
			if got := h.serverTask(title)["priority"]; got != float64(1) {
				t.Errorf("encrypted=%v: %s has priority %v", encrypted, title, got)
			}
		}
		if h.marked() != 2 || !strings.Contains(h.screen(), "Priority 1 for 2 tasks") {
			t.Errorf("encrypted=%v: %d marked, confirmation:\n%s", encrypted, h.marked(), h.screen())
		}

		// A move takes them off, leaves the others alone, and is one undo.
		h.key("t")
		if due("Buy milk") != "2026-12-03" || due("Email Sam about the offsite") != "2026-12-03" || due("Pay rent") != "2026-11-30" {
			t.Fatalf("encrypted=%v: after t: %v, %v, %v", encrypted, due("Buy milk"), due("Email Sam about the offsite"), due("Pay rent"))
		}
		if h.marked() != 0 || h.selectedTitle() != "Pay rent" || !strings.Contains(h.screen(), "Moved 2 tasks to Tomorrow") {
			t.Errorf("encrypted=%v: %d marked, %q selected:\n%s", encrypted, h.marked(), h.selectedTitle(), h.screen())
		}
		h.key("ctrl+z")
		if due("Buy milk") != "2026-12-02" || due("Email Sam about the offsite") != "2026-12-02" {
			t.Fatalf("encrypted=%v: undo: %v, %v", encrypted, due("Buy milk"), due("Email Sam about the offsite"))
		}
		h.key("ctrl+y")
		if due("Buy milk") != "2026-12-03" || due("Email Sam about the offsite") != "2026-12-03" {
			t.Fatalf("encrypted=%v: redo: %v, %v", encrypted, due("Buy milk"), due("Email Sam about the offsite"))
		}
	}
}

func TestMarkingKeys(t *testing.T) {
	h := newHarness(t, false)
	tasks := countTasks(agenda.Today(h.model().snap.Tasks, now, nil))

	// space marks too, and takes the mark off.
	h.selectTask("Pay rent")
	h.key("space")
	if h.marked() != 1 || !strings.Contains(h.rowOf("Pay rent"), "●") {
		t.Fatalf("space marked %d:\n%s", h.marked(), h.screen())
	}
	h.key("space")
	if h.marked() != 0 {
		t.Fatal("space didn't take the mark off")
	}

	// A range grows with shift+↓ and shrinks with shift+↑, across groups.
	h.key("shift+down", "shift+down")
	if h.marked() != 3 {
		t.Errorf("a range of %d, want 3:\n%s", h.marked(), h.screen())
	}
	h.key("shift+up")
	if h.marked() != 2 {
		t.Errorf("shrunk to %d, want 2", h.marked())
	}
	h.key("esc")
	if h.marked() != 0 {
		t.Fatal("esc kept the marks")
	}
	h.key("ctrl+a")
	if h.marked() != tasks {
		t.Errorf("ctrl+a marked %d of %d", h.marked(), tasks)
	}

	// What works on one task says so and changes nothing.
	for _, k := range []string{"N", "a", "D", "f2"} {
		h.key(k)
		if h.model().mode != modeNormal || !strings.Contains(h.screen(), "one task at a time") {
			t.Errorf("%s with several marked:\n%s", k, h.screen())
		}
	}
	// Another list starts without marks.
	h.key("tab")
	if h.marked() != 0 {
		t.Error("the marks went along to another list")
	}
}

func TestMarkedPrompts(t *testing.T) {
	h := newHarness(t, true)
	both := []string{"Buy milk", "Email Sam about the offsite"}
	h.mark(both...)
	check := func(field string, want any) {
		t.Helper()
		for _, title := range both {
			if got := h.serverTask(title)[field]; got != want {
				t.Errorf("%s: %s = %v, want %v", title, field, got, want)
			}
		}
	}
	h.key("e", "45")
	if s := h.screen(); !strings.Contains(s, "Estimate of 2 tasks") {
		t.Errorf("the prompt doesn't name them:\n%s", s)
	}
	h.key("enter")
	check("estimate_minutes", float64(45))
	h.key("d", "fri", "enter")
	check("deadline", "2026-12-04")
	h.key("Y", "l")
	check("energy", "low")

	// Labels: one some have is added to the others, then taken off them all.
	labels := func(title string) int { return len(h.serverTask(title)["labels"].([]any)) }
	milk, sam := labels("Buy milk"), labels("Email Sam about the offsite")
	h.key("L", "errands")
	if s := h.screen(); !strings.Contains(s, "on 1 of 2") {
		t.Errorf("the picker doesn't say one has it:\n%s", s)
	}
	h.key("enter")
	if labels("Buy milk") != milk || labels("Email Sam about the offsite") != sam+1 {
		t.Errorf("labels %d and %d, want %d and %d", labels("Buy milk"), labels("Email Sam about the offsite"), milk, sam+1)
	}
	h.key("L", "errands", "enter")
	if labels("Buy milk") != milk-1 || labels("Email Sam about the offsite") != sam {
		t.Errorf("after taking it off: %d and %d", labels("Buy milk"), labels("Email Sam about the offsite"))
	}
	// A new label is created once.
	before := len(h.model().snap.Labels)
	h.key("L", "brandnew", "enter")
	if got := len(h.model().snap.Labels); got != before+1 {
		t.Errorf("%d labels made for two tasks", got-before)
	}

	// A time alone leaves each task on its day.
	h.key("s", "5pm", "enter")
	for _, title := range both {
		if d := h.serverTask(title)["due"].(map[string]any); d["time"] != "17:00" || d["date"] != "2026-12-02" {
			t.Errorf("%s is due %v", title, d)
		}
	}

	// Into a project, then to the Trash, which asks first.
	h.mark(both...)
	h.key("m", "home", "enter")
	check("project_id", h.serverTask("Pay rent")["project_id"])
	h.mark(both...)
	h.key("delete")
	if !strings.Contains(h.screen(), "Delete 2 tasks?") {
		t.Errorf("doesn't ask:\n%s", h.screen())
	}
	h.key("y")
	for _, title := range both {
		if h.serverTask(title)["deleted_at"] == nil {
			t.Errorf("%s wasn't deleted", title)
		}
	}
	// In the Trash, r restores them both.
	h.key("gx")
	h.mark(both...)
	h.key("r")
	check("deleted_at", nil)
}

func TestMarkedParentAndSubtasks(t *testing.T) {
	// A parent takes its subtasks along: marking them too changes nothing.
	h := newHarness(t, true)
	h.key("gP", "home", "enter")
	all := []string{"Plan the trip", "Book flights", "Book a hotel"}
	h.mark(all...)
	h.key("delete", "y")
	for _, title := range all {
		if h.serverTask(title)["deleted_at"] == nil {
			t.Errorf("%s wasn't deleted", title)
		}
	}
	h.key("ctrl+z")
	for _, title := range all {
		if h.serverTask(title)["deleted_at"] != nil {
			t.Errorf("%s wasn't put back:\n%s", title, h.screen())
		}
	}
	h.mark(all...)
	h.key("c")
	if h.model().mode != modeNormal {
		t.Error("completing several asks about the parent")
	}
	for _, title := range all {
		if h.serverTask(title)["completed_at"] == nil {
			t.Errorf("%s wasn't completed", title)
		}
	}
	if !strings.Contains(h.screen(), "Completed 3 tasks") {
		t.Errorf("confirmation:\n%s", h.screen())
	}
}

func TestMarkedFocusAndEvening(t *testing.T) {
	h := newHarness(t, false)
	focus := func() int {
		_, ids := h.srv.Focus()
		if ids == "" {
			return 0
		}
		return len(strings.Split(ids, ","))
	}
	h.mark("Buy milk", "Pay rent", "Water the plants", "Standup notes")
	h.key("f")
	if focus() != 0 || !strings.Contains(h.screen(), "holds 3 tasks, and that would make 4") {
		t.Errorf("%d in the focus:\n%s", focus(), h.screen())
	}
	h.mark("Standup notes")
	h.key("f")
	if focus() != 3 || h.marked() != 0 {
		t.Errorf("%d in the focus, %d marked", focus(), h.marked())
	}
	h.mark("Buy milk", "Pay rent")
	h.key("f")
	if focus() != 1 {
		t.Errorf("%d left in the focus, want 1", focus())
	}

	// E puts in the ones that aren't, and takes them out once they all are.
	h.mark("Buy milk", "Read chapter 3")
	h.key("E")
	if h.serverTask("Buy milk")["evening"] != true || h.serverTask("Read chapter 3")["evening"] != true {
		t.Error("not both in This Evening")
	}
	h.key("esc")
	h.mark("Buy milk", "Read chapter 3")
	h.key("E")
	if h.serverTask("Buy milk")["evening"] != false || h.serverTask("Read chapter 3")["evening"] != false {
		t.Error("not both out of This Evening")
	}
}

func TestMarkedPartlyFails(t *testing.T) {
	h := newHarness(t, false)
	h.mark("Buy milk", "Pay rent")
	h.srv.FailWrites(1) // Pay rent, the first on the list; Buy milk goes through
	h.key("2")
	if s := h.screen(); !strings.Contains(s, "1 of 2 changes failed") || !strings.Contains(s, "ctrl+z undoes the others") {
		t.Errorf("the failure isn't told:\n%s", s)
	}
	if got := h.serverTask("Buy milk")["priority"]; got != float64(2) {
		t.Errorf("Buy milk has priority %v", got)
	}
	h.key("ctrl+z")
	if got := h.serverTask("Buy milk")["priority"]; got == float64(2) {
		t.Error("ctrl+z didn't undo the change that was made")
	}
	if n := len(h.model().pending); n != 0 {
		t.Errorf("%d rows still pending", n)
	}
}

// The selection stays in place when a task goes into the focus or This
// Evening, or comes out of it, as when it is moved to another day.
func TestFocusAndEveningKeepSelectionInPlace(t *testing.T) {
	for _, k := range []string{"f", "E"} {
		h := newHarness(t, false)
		h.selectTask("Email Sam about the offsite")
		next := h.model().lines[h.model().cursor+1].task.Title
		h.key(k)
		if got := h.selectedTitle(); got != next || got == "" {
			t.Errorf("%s: selected %q, want %q:\n%s", k, got, next, h.screen())
		}
		// Out again: the selection stays with the group's other task.
		h.selectTask("Water the plants")
		h.key(k)
		h.selectTask("Email Sam about the offsite")
		next = h.model().lines[h.model().cursor+1].task.Title
		h.key(k)
		if got := h.selectedTitle(); got != next || got == "" {
			t.Errorf("%s out: selected %q, want %q:\n%s", k, got, next, h.screen())
		}
	}
	// In the Inbox neither moves the task, so it stays selected.
	h := newHarness(t, false)
	h.key("gi")
	first := h.selectedTitle()
	h.key("f", "E")
	if got := h.selectedTitle(); got != first {
		t.Errorf("Inbox: selected %q, want %q", got, first)
	}
}

func TestTickGoesToTheNextList(t *testing.T) {
	h := newHarness(t, false)
	h.key("`")
	if h.model().view != viewUpcoming {
		t.Errorf("` went to %v", h.model().view)
	}
	h.key("`", "`")
	if h.model().view != viewToday {
		t.Errorf("` goes round to %v", h.model().view)
	}
}

func TestRNoLongerRefreshes(t *testing.T) {
	h := newHarness(t, false)
	gen := h.model().loadGen
	h.key("r")
	if h.model().loadGen != gen {
		t.Error("r refreshed")
	}
	h.key("ctrl+r")
	if h.model().loadGen == gen {
		t.Error("ctrl+r didn't refresh")
	}
}

// state is every task on the server, and today's focus, as text.
func state(t *testing.T, srv *fakeserver.Server) string {
	t.Helper()
	tasks := srv.Tasks()
	for _, row := range tasks {
		// When it was deleted or done is not part of what undo restores.
		for _, f := range []string{"deleted_at", "completed_at"} {
			row[f] = row[f] != nil
		}
		// A field never set reads as one that is cleared.
		for f, v := range row {
			if v == nil || v == "" || v == false {
				delete(row, f)
			}
		}
	}
	b, err := json.Marshal(tasks)
	if err != nil {
		t.Fatal(err)
	}
	_, focus := srv.Focus()
	return string(b) + focus
}

// Whatever was done, ctrl+z then ctrl+y leaves the server as the change did,
// and both can be repeated.
func TestRedo(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		for name, c := range map[string]struct {
			task string
			keys []string
		}{
			"complete":  {"Buy milk", []string{"c"}},
			"tomorrow":  {"Buy milk", []string{"t"}},
			"series":    {"Standup notes", []string{"s", "fri", "enter"}}, // t: it repeats tomorrow anyway
			"occurred":  {"Water the plants", []string{"c"}},
			"skip":      {"Water the plants", []string{"K"}},
			"repeat":    {"Standup notes", []string{"R"}},
			"priority":  {"Buy milk", []string{"1"}},
			"edit":      {"Buy milk", []string{"f2", " and bread p2 #Home @phone fri", "enter"}},
			"notes":     {"Buy milk", []string{"N", "two liters", "enter"}},
			"estimate":  {"Buy milk", []string{"e", "enter"}},
			"deadline":  {"Buy milk", []string{"d", "fri", "enter"}},
			"energy":    {"Buy milk", []string{"Y", "d"}},
			"label":     {"Buy milk", []string{"L", "errands", "enter"}},
			"project":   {"Buy milk", []string{"m", "home", "enter"}},
			"focus":     {"Buy milk", []string{"f"}},
			"evening":   {"Buy milk", []string{"E"}},
			"someday":   {"Buy milk", []string{"n"}},
			"parked":    {"Standup notes", []string{"n"}}, // ends its repeat
			"duplicate": {"Buy milk", []string{"D"}},
			"delete":    {"Buy milk", []string{"delete", "y"}},
			"add":       {"Buy milk", []string{"q", "Call Ana tomorrow p1", "enter"}},
			"subtask":   {"Buy milk", []string{"a", "Oat milk", "enter"}},
		} {
			h := newHarness(t, encrypted)
			before := state(t, h.srv)
			h.selectTask(c.task)
			h.key(c.keys...)
			if name == "estimate" { // already 15m: nothing to undo
				h.key("e", "backspace", "backspace", "backspace", "40", "enter")
			}
			after := state(t, h.srv)
			if after == before || len(h.model().undo) != 1 {
				t.Errorf("encrypted=%v %s: changed nothing, or left %d undos:\n%s", encrypted, name, len(h.model().undo), h.screen())
				continue
			}
			h.key("ctrl+z")
			undone := state(t, h.srv)
			if undone == after || len(h.model().redo) != 1 {
				t.Errorf("encrypted=%v %s: undo changed nothing, or left %d redos:\n%s", encrypted, name, len(h.model().redo), h.screen())
				continue
			}
			for range 2 {
				h.key("ctrl+y")
				if got := state(t, h.srv); got != after {
					t.Errorf("encrypted=%v %s: redo:\n got %s\nwant %s", encrypted, name, got, after)
				}
				h.key("ctrl+z")
				if got := state(t, h.srv); got != undone {
					t.Errorf("encrypted=%v %s: undo after redo:\n got %s\nwant %s", encrypted, name, got, undone)
				}
			}
			if encrypted {
				for _, w := range h.srv.Writes {
					if strings.Contains(w, "Buy milk") || strings.Contains(w, "two liters") {
						t.Errorf("%s: plaintext written: %s", name, w)
					}
				}
			}
		}
	}
}

func TestRedoIsDroppedByANewChange(t *testing.T) {
	h := newHarness(t, false)
	h.key("ctrl+y")
	if !strings.Contains(h.screen(), "Nothing to redo") {
		t.Errorf("screen:\n%s", h.screen())
	}
	h.selectTask("Buy milk")
	h.key("1", "ctrl+z")
	if len(h.model().redo) != 1 || !strings.Contains(h.screen(), "Undid") {
		t.Fatalf("%d to redo", len(h.model().redo))
	}
	h.key("2")
	if len(h.model().redo) != 0 {
		t.Error("a new change left something to redo")
	}
	h.key("ctrl+y")
	if got := h.serverTask("Buy milk")["priority"]; got != float64(2) {
		t.Errorf("priority %v", got)
	}

	// With the server away, ctrl+z and ctrl+y can be tried again.
	h.key("ctrl+z")
	h.srv.FailWrites(1)
	h.key("ctrl+y")
	if len(h.model().redo) != 1 || !strings.Contains(h.screen(), "ctrl+y tries again") {
		t.Errorf("%d to redo after a failure:\n%s", len(h.model().redo), h.screen())
	}
	h.key("ctrl+y")
	if got := h.serverTask("Buy milk")["priority"]; got != float64(2) || len(h.model().redo) != 0 {
		t.Errorf("priority %v, %d to redo", got, len(h.model().redo))
	}
}
