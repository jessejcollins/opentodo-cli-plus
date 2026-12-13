package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// tasksIn is the titles of the tasks listed in group, in order.
func (h *harness) tasksIn(group string) string {
	var out []string
	for _, l := range h.model().lines {
		if l.kind == lineTask && l.group == group {
			out = append(out, l.task.Title)
		}
	}
	return strings.Join(out, ", ")
}

func TestSavedViewPickerAndList(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		writes := len(h.srv.Writes)
		h.selectTask("Buy milk")

		// V lists the saved lists with their counts: no dashboard, no deleted view.
		h.key("gv")
		s := h.screen()
		for _, want := range []string{"Open view", "This week  9  ★", "Errands  2", "Home, by priority  5", "Billable hours  can’t be shown here"} {
			if !strings.Contains(s, want) {
				t.Fatalf("encrypted=%v: picker lacks %q:\n%s", encrypted, want, s)
			}
		}
		for _, absent := range []string{"Weekly review board", "Old view", "enc:"} {
			if strings.Contains(s, absent) {
				t.Errorf("encrypted=%v: picker shows %q:\n%s", encrypted, absent, s)
			}
		}
		// esc leaves the picker without opening anything.
		h.key("esc")
		if m := h.model(); m.viewOn || m.mode != modeNormal || h.selectedTitle() != "Buy milk" {
			t.Fatalf("encrypted=%v: after esc: view %v, mode %v, selected %q", encrypted, m.viewOn, m.mode, h.selectedTitle())
		}

		// enter opens the one chosen: grouped by due date, as the view asks.
		h.key("gv", "enter")
		m := h.model()
		if !m.viewOn || m.viewCount != 9 || m.mode != modeNormal {
			t.Fatalf("encrypted=%v: view %v, count %d:\n%s", encrypted, m.viewOn, m.viewCount, h.screen())
		}
		s = h.screen()
		for _, want := range []string{"This week  9 ", "Earlier  1", "Today · Wed Dec 2  5", "Tomorrow · Thu Dec 3  1", "Sat Dec 5  1", "Mon Dec 7  1", "close view"} {
			if !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: view lacks %q:\n%s", encrypted, want, s)
			}
		}
		if got := h.tasksIn(agenda.ViewKey + "earlier"); got != "Pay rent" {
			t.Errorf("encrypted=%v: Earlier holds %q", encrypted, got)
		}
		// Timed first, then by priority, as within a day.
		if got := h.tasksIn(agenda.ViewKey + "due:2026-12-02"); got != "Standup notes, Email Sam about the offsite, Water the plants, Buy milk, Read chapter 3" {
			t.Errorf("encrypted=%v: today holds %q", encrypted, got)
		}
		for _, absent := range []string{"Plan the trip", "Someday idea", "Already done"} {
			if h.listed(absent) {
				t.Errorf("encrypted=%v: %q is listed", encrypted, absent)
			}
		}
		// esc goes back to the list, on the task selected before.
		h.key("esc")
		if m := h.model(); m.viewOn || h.selectedTitle() != "Buy milk" || h.groupOf("Buy milk") != "2026-12-02" {
			t.Errorf("encrypted=%v: after closing: view %v, selected %q", encrypted, m.viewOn, h.selectedTitle())
		}
		// Looking at views writes nothing.
		if len(h.srv.Writes) != writes {
			t.Errorf("encrypted=%v: views wrote %v", encrypted, h.srv.Writes[writes:])
		}
	}
}

func TestSavedViewLayouts(t *testing.T) {
	h := newHarness(t, true)

	// No grouping, by title; typing in the picker filters it.
	h.key("gv", "err", "enter")
	if got := h.tasksIn(agenda.ViewKey + "all"); got != "Buy milk, Water the plants" {
		t.Fatalf("Errands lists %q:\n%s", got, h.screen())
	}

	// By priority, 1 first, with completed tasks in their own group and
	// subtasks under their parent.
	h.key("gv", "home", "enter")
	for group, want := range map[string]string{
		agenda.ViewKey + "p1":   "Pay rent",
		agenda.ViewKey + "p2":   "Renew passport",
		agenda.ViewKey + "p4":   "Plan the trip, Book a hotel, Book flights",
		agenda.ViewCompletedKey: "Check passport dates",
	} {
		if got := h.tasksIn(group); got != want {
			t.Errorf("%s holds %q, want %q", group, got, want)
		}
	}
	for _, l := range h.model().lines {
		if l.kind != lineTask {
			continue
		}
		want := 0
		if l.task.Title == "Book a hotel" || l.task.Title == "Book flights" {
			want = 1
		}
		if l.depth != want {
			t.Errorf("%q is at depth %d, want %d", l.task.Title, l.depth, want)
		}
	}
	if s := h.screen(); !strings.Contains(s, "Home, by priority  5") || !strings.Contains(s, "Completed  1") {
		t.Errorf("header or Completed group missing:\n%s", s)
	}

	// → still opens a task's subtasks, and ← comes back to the view.
	h.selectTask("Plan the trip")
	h.key("right")
	if len(h.model().sub) != 1 || !h.listed("Book flights") || h.listed("Pay rent") {
		t.Fatalf("subtasks of a task in a view:\n%s", h.screen())
	}
	h.key("left")
	if m := h.model(); !m.viewOn || len(m.sub) != 0 || h.selectedTitle() != "Plan the trip" {
		t.Fatalf("back from the subtasks: view %v, selected %q", m.viewOn, h.selectedTitle())
	}

	// tab leaves the view for the next list; / leaves it for a search.
	h.key("tab")
	if m := h.model(); m.viewOn || m.view != viewUpcoming {
		t.Errorf("tab: view %v, list %v", m.viewOn, m.view)
	}
	h.key("gv", "enter", "/")
	if m := h.model(); m.viewOn || !m.searchOn {
		t.Errorf("/: view %v, search %v", m.viewOn, m.searchOn)
	}
	// And V from a search leaves the search for the view.
	h.key("milk", "enter", "gv", "enter")
	if m := h.model(); !m.viewOn || m.searchOn || m.query != "" {
		t.Errorf("V from a search: view %v, search %v", m.viewOn, m.searchOn)
	}
}

func TestSavedViewActions(t *testing.T) {
	h := newHarness(t, true)

	// Moving a task takes it to another group of a view grouped by date;
	// the selection stays where it was.
	h.key("gv", "enter")
	h.selectTask("Buy milk")
	h.key("t")
	if got := h.groupOf("Buy milk"); got != agenda.ViewKey+"due:2026-12-03" {
		t.Fatalf("after t, Buy milk is in %q:\n%s", got, h.screen())
	}
	if dueDate(h.serverTask("Buy milk")) != "2026-12-03" {
		t.Fatal("t in a view didn't move the task")
	}
	if h.selectedTitle() != "Read chapter 3" {
		t.Errorf("selection followed the task: %q", h.selectedTitle())
	}

	// Completing a task takes it out of a view of open tasks.
	h.key("gv", "err", "enter")
	h.selectTask("Buy milk")
	h.key("c")
	if h.listed("Buy milk") || h.selectedTitle() != "Water the plants" || h.model().viewCount != 1 {
		t.Fatalf("after completing: selected %q, count %d:\n%s", h.selectedTitle(), h.model().viewCount, h.screen())
	}

	// In a view that shows completed tasks it goes to Completed, and the
	// selection moves on to an open task; c there reopens it.
	h.key("gv", "home", "enter")
	h.selectTask("Pay rent")
	h.key("c")
	if got := h.groupOf("Pay rent"); got != agenda.ViewCompletedKey {
		t.Fatalf("completed task is in %q:\n%s", got, h.screen())
	}
	if h.selectedTitle() != "Renew passport" {
		t.Errorf("after completing, selected %q", h.selectedTitle())
	}
	h.selectTask("Pay rent")
	if s := h.screen(); !strings.Contains(s, "reopen") {
		t.Errorf("no reopen key for a completed task:\n%s", s)
	}
	h.key("c")
	if got := h.groupOf("Pay rent"); got != agenda.ViewKey+"p1" || h.serverTask("Pay rent")["completed_at"] != nil {
		t.Fatalf("reopened task is in %q", got)
	}

	// A task typed in a view gets no date of its own: a view isn't Today.
	h.key("q")
	if s := h.screen(); !strings.Contains(s, "only if it matches the view") || strings.Contains(s, "no date → today") {
		t.Errorf("new-task hint in a view:\n%s", s)
	}
	h.key("Call the plumber", "enter")
	if due := h.serverTask("Call the plumber")["due"]; due != nil {
		t.Errorf("a task added in a view got the date %v", due)
	}
	if h.listed("Call the plumber") || !h.model().viewOn {
		t.Errorf("a task that doesn't match is listed, or the view closed:\n%s", h.screen())
	}
}

func TestSavedViewByLabelKeepsTheLineSelected(t *testing.T) {
	h := newHarness(t, false)
	h.srv.AddView("By label", `@errands | @"waiting for"`, map[string]any{"group_by": "label"})
	h.selectTask("Buy milk")
	h.key("L", "wait", "enter") // now it has both labels
	h.key("gv", "label", "enter")

	// It is listed under each label.
	var at []int
	m := h.model()
	for i, l := range m.lines {
		if l.kind == lineTask && l.task.Title == "Buy milk" {
			at = append(at, i)
		}
	}
	if len(at) != 2 {
		t.Fatalf("Buy milk is listed %d times:\n%s", len(at), h.screen())
	}
	// Acting on the second one keeps the selection there after the reload.
	m.cursor, m.selID = at[1], m.lines[at[1]].task.ID
	h.m = m
	h.key("2")
	if got := h.model().cursor; got != at[1] {
		t.Errorf("the selection jumped from line %d to %d:\n%s", at[1], got, h.screen())
	}
	if p := h.serverTask("Buy milk")["priority"]; p != float64(2) {
		t.Errorf("priority is %v", p)
	}
}

func TestSavedViewProblems(t *testing.T) {
	h := newHarness(t, true)
	// A query that uses something otclip can't work out lists nothing.
	h.key("gv", "bill", "enter")
	s := h.screen()
	if !strings.Contains(s, "otclip can’t show this view: its query uses tracked time.") || !strings.Contains(s, "Its query is: tracked > 1h") {
		t.Errorf("no explanation:\n%s", s)
	}
	if _, ok := h.model().selected(); ok || strings.Contains(s, "Billable hours  0") {
		t.Errorf("a view that can't be shown lists tasks or a count:\n%s", s)
	}

	// So does one that names another member, whom otclip can't look up.
	h.srv.AddView("Not Sam's", "!assigned: sam", nil)
	h.key("ctrl+r", "gv", "sam", "enter")
	if s := h.screen(); !strings.Contains(s, "its query uses other members by name.") || h.listed("Pay rent") {
		t.Errorf("a view naming another member:\n%s", s)
	}

	// A query from a newer OpenTodo shows its parse error, not wrong results.
	h.srv.AddView("Newer", "urgent & p1", nil)
	// A name nothing has is a warning; the rest of the query still works.
	h.srv.AddView("Calls", "@call | p1", nil)
	gone := h.srv.AddView("Empty", "p1 & p2", nil)
	h.key("ctrl+r", "gv", "newer", "enter")
	if s := h.screen(); !strings.Contains(s, `This view’s query can’t be read: Unknown term "urgent" at position 1`) {
		t.Errorf("no parse error:\n%s", s)
	}
	h.key("gv", "calls", "enter")
	if s := h.screen(); !strings.Contains(s, `No label named "call"`) || !h.listed("Pay rent") || h.listed("Buy milk") {
		t.Errorf("unknown label:\n%s", s)
	}
	h.key("gv", "empty", "enter")
	if s := h.screen(); !strings.Contains(s, "No task matches this view") {
		t.Errorf("no empty message:\n%s", s)
	}

	// A view deleted elsewhere while it is open: back to the list.
	h.srv.DeleteView(gone)
	h.key("ctrl+r")
	if m := h.model(); m.viewOn || !strings.Contains(h.screen(), "That view was deleted") || !h.listed("Pay rent") {
		t.Errorf("after the view was deleted: view %v\n%s", m.viewOn, h.screen())
	}
}

func TestSavedViewsOnAnOlderServer(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{NoViews: true}, Options{})
	if !h.listed("Pay rent") {
		t.Fatalf("tasks didn't load:\n%s", h.screen())
	}
	h.key("gv")
	if m := h.model(); m.mode != modeNormal || !strings.Contains(h.screen(), "Couldn't load your saved views") {
		t.Errorf("V without views: mode %v\n%s", m.mode, h.screen())
	}
}

func TestSavedViewFollowsTheWeekStart(t *testing.T) {
	// Wednesday 2 December: a week that starts on Saturday ends on Friday
	// the 4th, one that starts on Monday on Sunday the 6th.
	for start, want := range map[time.Weekday]bool{time.Saturday: false, time.Monday: true} {
		h := newHarnessWith(t, false, fakeserver.Options{}, Options{WeekStart: start})
		h.srv.AddView("Week", "due = this week", nil)
		h.key("ctrl+r", "gv", "week", "enter")
		if !h.model().viewOn || !h.listed("Dentist appointment") {
			t.Fatalf("week starting %v:\n%s", start, h.screen())
		}
		if got := h.listed("Weekly review"); got != want { // due Saturday the 5th
			t.Errorf("week starting %v: Saturday's task listed = %v, want %v", start, got, want)
		}
	}
}
