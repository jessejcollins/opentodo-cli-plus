package tui

import (
	"slices"
	"strings"
	"testing"
)

// g n, g o and g c open Anytime, Someday and Completed in place of the list,
// and esc goes back.
func TestPlaces(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		header := func() string { return strings.SplitN(h.screen(), "\n", 3)[1] }

		// Anytime: open tasks with no date, no deadline and no start.
		h.key("gn")
		if !strings.Contains(header(), "Anytime") {
			t.Errorf("encrypted=%v: header: %s", encrypted, header())
		}
		for title, want := range map[string]bool{"Someday idea": true, "Book flights": true, "Buy milk": false, "Learn the cello": false} {
			if h.listed(title) != want {
				t.Errorf("encrypted=%v: Anytime lists %s: %v, want %v\n%s", encrypted, title, !want, want, h.screen())
			}
		}
		h.key("esc")
		if m := h.model(); m.viewOn || m.view != viewToday || !h.listed("Buy milk") {
			t.Errorf("encrypted=%v: esc didn't go back to Today", encrypted)
		}

		// Someday: n brings a task back, ctrl+z parks it again, and q parks
		// a new one.
		h.key("go")
		if !h.listed("Learn the cello") || h.listed("Someday idea") {
			t.Errorf("encrypted=%v: Someday:\n%s", encrypted, h.screen())
		}
		if row := h.rowOf("Learn the cello"); strings.Contains(row, "◌ someday") {
			t.Errorf("encrypted=%v: a mark Someday already says:\n%s", encrypted, row)
		}
		h.selectTask("Learn the cello")
		h.key("n")
		if h.listed("Learn the cello") || !strings.Contains(h.screen(), "Nothing in Someday") {
			t.Errorf("encrypted=%v: still in Someday, or no note:\n%s", encrypted, h.screen())
		}
		h.key("ctrl+z")
		if !h.listed("Learn the cello") {
			t.Errorf("encrypted=%v: undo didn't park it again", encrypted)
		}
		h.key("q", "Learn piano", "enter")
		if got := h.serverTask("Learn piano"); got["start"] != "someday" || got["due"] != nil {
			t.Errorf("encrypted=%v: added in Someday: %v", encrypted, got)
		}
		if !h.listed("Learn piano") {
			t.Errorf("encrypted=%v: the new task isn't in Someday:\n%s", encrypted, h.screen())
		}

		// Completed: by day, newest first; c reopens a task.
		h.key("gc")
		if !h.listed("Already done") || !h.listed("Check passport dates") || h.listed("Buy milk") {
			t.Errorf("encrypted=%v: Completed:\n%s", encrypted, h.screen())
		}
		if g := h.groupOf("Already done"); g != "done:2026-12-02" {
			t.Errorf("encrypted=%v: Already done is in %q", encrypted, g)
		}
		h.selectTask("Already done")
		h.key("c")
		if h.serverTask("Already done")["completed_at"] != nil || h.listed("Already done") {
			t.Errorf("encrypted=%v: c didn't reopen it, or it's still listed", encrypted)
		}

		// g i goes back to a list from a place.
		h.key("gi")
		if m := h.model(); m.viewOn || m.view != viewInbox {
			t.Errorf("encrypted=%v: g i from a place shows %v (view open %v)", encrypted, m.view, m.viewOn)
		}
	}
}

// g x opens the Trash, where r restores a task with the subtasks deleted with
// it, and nothing else changes a deleted task.
func TestTrash(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.key("gx")
		if !h.listed("Old shopping list") {
			t.Fatalf("encrypted=%v: the Trash:\n%s", encrypted, h.screen())
		}
		h.selectTask("Old shopping list")
		writes := len(h.srv.Writes)
		h.key("c", "1", "t")
		if len(h.srv.Writes) != writes || !strings.Contains(h.screen(), "is in the Trash: r restores it") {
			t.Errorf("encrypted=%v: a deleted task was changed (%d writes):\n%s", encrypted, len(h.srv.Writes)-writes, h.screen())
		}
		h.key("r")
		if h.serverTask("Old shopping list")["deleted_at"] != nil || h.listed("Old shopping list") {
			t.Errorf("encrypted=%v: r didn't restore it", encrypted)
		}
		if !strings.Contains(h.screen(), "Restored “Old shopping list”") || !strings.Contains(h.screen(), "The Trash is empty") {
			t.Errorf("encrypted=%v: no confirmation or note:\n%s", encrypted, h.screen())
		}
		h.key("ctrl+z")
		if h.serverTask("Old shopping list")["deleted_at"] == nil || !h.listed("Old shopping list") {
			t.Errorf("encrypted=%v: undo didn't put it back in the Trash", encrypted)
		}

		// A task deleted with its subtasks comes back with them.
		h.key("esc", "gu")
		h.selectTask("Plan the trip")
		h.key("delete", "y", "gx")
		for _, title := range []string{"Plan the trip", "Book flights", "Book a hotel", "Check passport dates"} {
			if !h.listed(title) {
				t.Errorf("encrypted=%v: %s isn't in the Trash:\n%s", encrypted, title, h.screen())
			}
		}
		h.selectTask("Plan the trip")
		h.key("r")
		for _, title := range []string{"Plan the trip", "Book flights", "Book a hotel", "Check passport dates"} {
			if h.serverTask(title)["deleted_at"] != nil {
				t.Errorf("encrypted=%v: %s wasn't restored", encrypted, title)
			}
		}
		if s := h.screen(); !strings.Contains(s, "Restored “Plan the trip” and 3 subtasks") {
			t.Errorf("encrypted=%v: no confirmation:\n%s", encrypted, s)
		}
	}
}

// g l and g P list the labels and projects; enter shows one's open tasks, and
// a task added there gets the label or project.
func TestLabelAndProjectPlaces(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		header := func() string { return strings.SplitN(h.screen(), "\n", 3)[1] }

		h.key("gl")
		if m := h.model(); m.mode != modePickView || m.pickKind != pickLabels || !strings.Contains(h.screen(), "@ Labels") {
			t.Fatalf("encrypted=%v: g l opened mode %v, %q:\n%s", encrypted, m.mode, m.pickKind, h.screen())
		}
		h.key("err", "enter")
		if !strings.Contains(header(), "@errands") || !h.listed("Buy milk") || !h.listed("Water the plants") || h.listed("Pay rent") {
			t.Errorf("encrypted=%v: @errands:\n%s", encrypted, h.screen())
		}
		h.key("q", "Post the parcel", "enter")
		if labels := h.labelsOf("Post the parcel"); labels != "errands" {
			t.Errorf("encrypted=%v: added in @errands with labels %q", encrypted, labels)
		}

		h.key("gP")
		if !strings.Contains(h.screen(), "# Projects") || slices.ContainsFunc(h.model().picks, func(p pick) bool { return p.name == "Inbox" }) {
			t.Errorf("encrypted=%v: g P:\n%s", encrypted, h.screen())
		}
		h.key("home", "enter")
		if !strings.Contains(header(), "#Home") {
			t.Errorf("encrypted=%v: header: %s", encrypted, header())
		}
		for title, want := range map[string]bool{"Pay rent": true, "Plan the trip": true, "Book flights": true, "Buy milk": false, "Check passport dates": false} {
			if h.listed(title) != want {
				t.Errorf("encrypted=%v: #Home lists %s: %v, want %v\n%s", encrypted, title, !want, want, h.screen())
			}
		}
		if row := h.rowOf("Pay rent"); strings.Contains(row, "#Home") || strings.Contains(row, "Inbox") {
			t.Errorf("encrypted=%v: the row names the project the header names:\n%s", encrypted, row)
		}
		writes := len(h.srv.Writes)
		h.key("q", "Fix the fence", "enter")
		home, _ := h.serverTask("Pay rent")["project_id"].(string)
		if got := h.serverTask("Fix the fence")["project_id"]; got != home {
			t.Errorf("encrypted=%v: added in #Home to %v", encrypted, got)
		}
		if !h.listed("Fix the fence") {
			t.Errorf("encrypted=%v: the new task isn't listed:\n%s", encrypted, h.screen())
		}
		if encrypted && slices.ContainsFunc(h.srv.Writes[writes:], func(w string) bool { return strings.Contains(w, "Fix the fence") }) {
			t.Error("plaintext written")
		}
	}
}

// Adding in a label's, a project's or the Someday list says what the new task
// gets from it, before anything is typed and as long as it applies.
func TestAddingSaysWhatTheListGives(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		check := func(when string, has bool, what string) {
			t.Helper()
			preview := ""
			for _, l := range strings.Split(h.screen(), "\n") {
				if l = strings.TrimSpace(l); strings.HasPrefix(l, "→") {
					preview = l
				}
			}
			if strings.Contains(preview, what) != has {
				t.Errorf("encrypted=%v: %s: the preview is %q, %s in it: want %v\n%s", encrypted, when, preview, what, has, h.screen())
			}
		}
		h.key("gP", "home", "enter", "q")
		check("in #Home", true, "#Home")
		if s := h.screen(); !strings.Contains(s, "goes in #Home unless you type another #project") || strings.Contains(s, "#Family") {
			t.Errorf("encrypted=%v: in #Home:\n%s", encrypted, s)
		}
		h.key("Fix the gate tomorrow")
		check("with a date", true, "#Home")
		h.key(" #work ")
		check("with another project", false, "#Home")
		check("with another project", true, "#Work")
		h.key("esc", "q", "Fix the gate tomorrow", "enter")
		if s := h.screen(); !strings.Contains(s, "Added “Fix the gate” · Tomorrow · Thu Dec 3 · #Home") {
			t.Errorf("encrypted=%v: the message doesn't name the project:\n%s", encrypted, s)
		}

		h.key("gl", "err", "enter", "q")
		check("in @errands", true, "@errands")
		h.key("Post it")
		check("typed in @errands", true, "@errands")
		h.key("enter")
		if s := h.screen(); !strings.Contains(s, "Added “Post it” · the Inbox · @errands") {
			t.Errorf("encrypted=%v: the message doesn't name the label:\n%s", encrypted, s)
		}

		h.key("go", "q")
		check("in Someday", true, "Someday")
		h.key("Learn piano fri")
		check("in Someday with a date", false, "Someday")

		// A subtask goes with its parent, whatever the list.
		h.key("esc", "gl", "err", "enter")
		h.selectTask("Buy milk")
		h.key("a", "Oat milk")
		check("a subtask", false, "@errands")
		h.key("enter")
		if labels := h.labelsOf("Oat milk"); labels != "" {
			t.Errorf("encrypted=%v: the subtask got %q", encrypted, labels)
		}
	}
}

// The ? list says where g goes, and so does g's own prompt.
func TestGoPlacesAreListed(t *testing.T) {
	h := newHarness(t, false)
	h.key("?")
	for _, want := range []string{"g  go to…", "gn  Anytime", "go  Someday", "gc  Completed", "gx  Trash", "gl  a label…", "gP  a project…", "gv  saved views"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("? lacks %q:\n%s", want, s)
		}
	}
	h.key("?", "g")
	for _, want := range []string{"n  Anytime", "x  Trash", "P  a project…", "s  settings", "esc  cancel"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("g's prompt lacks %q:\n%s", want, s)
		}
	}
}
