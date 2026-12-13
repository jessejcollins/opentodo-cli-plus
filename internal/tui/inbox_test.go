package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

// headerLine is the line with the tabs.
func (h *harness) headerLine() string {
	for _, l := range strings.Split(h.screen(), "\n") {
		if strings.Contains(l, "OpenTodo") {
			return l
		}
	}
	return ""
}

func TestInboxIsLeftOfTodayAndTodayOpensFirst(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		if h.model().view != viewToday || !h.listed("Pay rent") {
			t.Fatalf("encrypted=%v: otclip opened on %v:\n%s", encrypted, h.model().view, h.screen())
		}
		head := h.headerLine()
		in, to, up := strings.Index(head, "Inbox  1"), strings.Index(head, "Today  6"), strings.Index(head, "Upcoming  5")
		if in < 0 || in > to || to > up {
			t.Errorf("encrypted=%v: tabs are %q", encrypted, head)
		}

		// tab goes round to the right, shift+tab to the left.
		h.key("tab")
		if h.model().view != viewUpcoming {
			t.Fatalf("tab from Today: %v", h.model().view)
		}
		h.key("tab")
		if h.model().view != viewInbox {
			t.Fatalf("tab from Upcoming: %v", h.model().view)
		}
		// The Inbox: no project and no date. Read chapter 3 has no project
		// but is due today, so it has its place already.
		if !h.listed("Someday idea") || h.groupOf("Someday idea") != agenda.InboxKey || h.selectedTitle() != "Someday idea" {
			t.Errorf("encrypted=%v: the Inbox:\n%s", encrypted, h.screen())
		}
		// A row says how long its task has waited, in place of a project.
		if !strings.Contains(h.screen(), "added 3 days ago") {
			t.Errorf("encrypted=%v: the row doesn't say when it was added:\n%s", encrypted, h.screen())
		}
		for _, absent := range []string{"Read chapter 3", "Pay rent", "Plan the trip", "Already done", "enc:"} {
			if strings.Contains(h.screen(), absent) {
				t.Errorf("encrypted=%v: the Inbox shows %q:\n%s", encrypted, absent, h.screen())
			}
		}
		h.key("tab")
		if h.model().view != viewToday {
			t.Fatalf("tab from the Inbox: %v", h.model().view)
		}
		h.key("shift+tab")
		if h.model().view != viewInbox {
			t.Fatalf("shift+tab from Today: %v", h.model().view)
		}
	}
}

func TestInboxAddAndSort(t *testing.T) {
	h := newHarness(t, true)
	h.key("shift+tab")
	count := func() int { return h.model().counts[viewInbox] }

	// A task typed with no date and no project stays in the Inbox.
	h.key("q")
	if s := h.screen(); !strings.Contains(s, "stays here unless you type a date or a #project") || strings.Contains(s, "no date → today") {
		t.Errorf("the prompt doesn't say where the task goes:\n%s", s)
	}
	h.key("Call the bank", "enter")
	task := h.serverTask("Call the bank")
	if task["due"] != nil || task["project_id"] != nil {
		t.Fatalf("added in the Inbox: %+v", task)
	}
	if h.selectedTitle() != "Call the bank" || count() != 2 || !strings.Contains(h.screen(), "· the Inbox") ||
		!strings.Contains(h.screen(), "added today") {
		t.Fatalf("selected %q, %d in the Inbox:\n%s", h.selectedTitle(), count(), h.screen())
	}
	// One with a date or a project goes there, and the line says where.
	h.key("q", "Book the dentist tomorrow", "enter")
	if h.listed("Book the dentist") || count() != 2 || !strings.Contains(h.screen(), "Tomorrow") {
		t.Errorf("a dated task is in the Inbox (%d):\n%s", count(), h.screen())
	}
	h.key("q", "File the receipts #Home", "enter")
	if h.listed("File the receipts") || count() != 2 || !strings.Contains(h.screen(), "#Home") {
		t.Errorf("a task with a project is in the Inbox (%d):\n%s", count(), h.screen())
	}

	// A date sorts a task out of the Inbox, and undo brings it back.
	h.selectTask("Call the bank")
	h.key("T")
	if dueDate(h.serverTask("Call the bank")) != "2026-12-02" || h.listed("Call the bank") || count() != 1 {
		t.Fatalf("after T: due %q, %d in the Inbox:\n%s", dueDate(h.serverTask("Call the bank")), count(), h.screen())
	}
	if h.selectedTitle() != "Someday idea" {
		t.Errorf("the selection went to %q", h.selectedTitle())
	}
	h.key("ctrl+z")
	if h.serverTask("Call the bank")["due"] != nil || !h.listed("Call the bank") || count() != 2 {
		t.Fatalf("after undo: %+v", h.serverTask("Call the bank"))
	}

	// Subtasks are listed under their parent and counted. One with a date
	// of its own stays with its parent, and its row says the day.
	h.selectTask("Someday idea")
	h.key("a", "First step", "enter")
	if l := h.line("First step"); l.depth != 1 || !agenda.IsInboxGroup(l.group) || count() != 3 {
		t.Fatalf("subtask at depth %d in %q, %d in the Inbox:\n%s", l.depth, l.group, count(), h.screen())
	}
	h.selectTask("First step")
	h.key("t")
	if dueDate(h.serverTask("First step")) != "2026-12-03" || !h.listed("First step") || h.selectedTitle() != "First step" || count() != 3 {
		t.Fatalf("a dated subtask left its parent:\n%s", h.screen())
	}
	if !strings.Contains(h.screen(), "tomorrow") {
		t.Errorf("the subtask's row doesn't say its day:\n%s", h.screen())
	}
	// Giving the parent a date takes both.
	h.selectTask("Someday idea")
	h.key("t")
	if h.listed("Someday idea") || h.listed("First step") || count() != 1 {
		t.Fatalf("after dating the parent, %d in the Inbox:\n%s", count(), h.screen())
	}

	// An empty Inbox says so.
	h.selectTask("Call the bank")
	h.key("c")
	if count() != 0 || !strings.Contains(h.screen(), "Nothing to sort") || !strings.Contains(h.headerLine(), "Inbox  0") {
		t.Errorf("the empty Inbox:\n%s", h.screen())
	}
	for _, w := range h.srv.Writes {
		if strings.Contains(w, "Call the bank") || strings.Contains(w, "First step") {
			t.Errorf("plaintext title sent: %s", w)
		}
	}
}

func TestInboxSections(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.key("shift+tab", "q", "Loose end", "enter")
		// Another device makes two sections in the Inbox and files a task.
		h.srv.AddSection("Empty", "")
		work := h.srv.AddSection("Work", "")
		id, _ := h.srv.TaskByTitle("Someday idea")
		h.srv.SetTaskField(id, "section_id", work)
		h.key("ctrl+r")

		var titles []string
		for _, l := range h.model().lines {
			if l.kind == lineHeader {
				titles = append(titles, l.text)
			}
		}
		if !slices.Equal(titles, []string{"No section", "Work"}) {
			t.Fatalf("encrypted=%v: groups %v:\n%s", encrypted, titles, h.screen())
		}
		if h.groupOf("Loose end") != agenda.InboxKey || h.groupOf("Someday idea") != agenda.InboxKey+":"+work {
			t.Errorf("encrypted=%v: Loose end in %q, Someday idea in %q", encrypted, h.groupOf("Loose end"), h.groupOf("Someday idea"))
		}
		if c := h.model().counts[viewInbox]; c != 2 {
			t.Errorf("encrypted=%v: %d in the Inbox", encrypted, c)
		}
	}
}

func TestSearchJumpsToTheInbox(t *testing.T) {
	h := newHarness(t, false)
	// From Today, a result listed only in the Inbox switches to it.
	h.key("/", "someday", "enter", "esc")
	if h.model().view != viewInbox || h.selectedTitle() != "Someday idea" {
		t.Fatalf("jump: view %v, selected %q", h.model().view, h.selectedTitle())
	}
	// And from the Inbox, one listed only in Upcoming.
	h.key("/", "passport", "enter", "esc")
	if h.model().view != viewUpcoming || h.selectedTitle() != "Renew passport" {
		t.Fatalf("jump: view %v, selected %q", h.model().view, h.selectedTitle())
	}
}
