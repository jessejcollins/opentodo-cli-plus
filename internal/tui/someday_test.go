package tui

import (
	"encoding/json"
	"strings"
	"testing"
)

// sameJSON reports whether a and b read the same as JSON.
func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// D copies a task and its open subtasks right after it, and selects the copy.
func TestDuplicate(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		count := func(title string) int { return len(h.srv.TasksByTitle(title)) }

		h.key("gu")
		h.selectTask("Plan the trip")
		writes := len(h.srv.Writes)
		h.key("D")
		ids := h.srv.TasksByTitle("Plan the trip")
		if len(ids) != 2 {
			t.Fatalf("encrypted=%v: %d tasks called Plan the trip", encrypted, len(ids))
		}
		orig, copied := h.srv.Task(ids[0]), h.srv.Task(ids[1])
		for _, f := range []string{"project_id", "due", "priority"} {
			if got, want := copied[f], orig[f]; !sameJSON(got, want) {
				t.Errorf("encrypted=%v: the copy's %s is %v, want %v", encrypted, f, got, want)
			}
		}
		if copied["position"].(float64) <= orig["position"].(float64) {
			t.Errorf("encrypted=%v: the copy isn't after the original: %v, %v", encrypted, copied["position"], orig["position"])
		}
		// Its open subtasks come with it, under the copy; the completed one doesn't.
		for title, want := range map[string]int{"Book flights": 2, "Book a hotel": 2, "Check passport dates": 1} {
			if got := count(title); got != want {
				t.Errorf("encrypted=%v: %d tasks called %s, want %d", encrypted, got, title, want)
			}
		}
		for _, title := range []string{"Book flights", "Book a hotel"} {
			subs := h.srv.TasksByTitle(title)
			if p := h.srv.Task(subs[len(subs)-1])["parent_id"]; p != ids[1] {
				t.Errorf("encrypted=%v: the copy of %s is under %v, want %s", encrypted, title, p, ids[1])
			}
		}
		if got := h.model().selID; got != ids[1] {
			t.Errorf("encrypted=%v: selected %s, want the copy %s", encrypted, got, ids[1])
		}
		if s := h.screen(); !strings.Contains(s, "Duplicated “Plan the trip” with 2 subtasks") {
			t.Errorf("encrypted=%v: no confirmation:\n%s", encrypted, s)
		}
		if encrypted {
			for _, w := range h.srv.Writes[writes:] {
				if strings.Contains(w, "Plan the trip") || strings.Contains(w, "Book") {
					t.Errorf("plaintext written: %s", w)
				}
			}
		}

		// Undo moves the copies to the Trash.
		h.key("ctrl+z")
		for _, title := range []string{"Plan the trip", "Book flights", "Book a hotel"} {
			if got := count(title); got != 1 {
				t.Errorf("encrypted=%v: after undo, %d tasks called %s", encrypted, got, title)
			}
		}

		// Notes, deadline, labels and estimate are copied too.
		h.key("gt")
		for _, title := range []string{"Email Sam about the offsite", "Buy milk"} {
			h.selectTask(title)
			h.key("D")
			ids := h.srv.TasksByTitle(title)
			if len(ids) != 2 {
				t.Fatalf("encrypted=%v: %d tasks called %s", encrypted, len(ids), title)
			}
			orig, copied := h.srv.Task(ids[0]), h.srv.Task(ids[1])
			for _, f := range []string{"deadline", "labels", "estimate_minutes", "priority"} {
				if !sameJSON(copied[f], orig[f]) {
					t.Errorf("encrypted=%v: %s: the copy's %s is %v, want %v", encrypted, title, f, copied[f], orig[f])
				}
			}
			if got, want := h.srv.Plain(ids[1], "description"), h.srv.Plain(ids[0], "description"); got != want {
				t.Errorf("encrypted=%v: %s: the copy's notes are %q, want %q", encrypted, title, got, want)
			}
		}
	}
}

// n parks a task in Someday, or brings it back, as in OpenTodo.
func TestSomeday(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		task := func() map[string]any { return h.serverTask("Read chapter 3") }

		// Parking clears the date and This Evening, and the task leaves Today.
		h.selectTask("Read chapter 3")
		if got := h.model().activeKeys().Someday.Help().Desc; got != "someday" {
			t.Errorf("encrypted=%v: n is labelled %q", encrypted, got)
		}
		h.key("n")
		if got := task(); got["start"] != "someday" || got["due"] != nil || got["evening"] != false {
			t.Fatalf("encrypted=%v: on the server: %v", encrypted, got)
		}
		if h.listed("Read chapter 3") {
			t.Errorf("encrypted=%v: still in Today:\n%s", encrypted, h.screen())
		}
		if s := h.screen(); !strings.Contains(s, "Parked “Read chapter 3” in Someday") {
			t.Errorf("encrypted=%v: no confirmation:\n%s", encrypted, s)
		}

		// Undo puts it all back.
		h.key("ctrl+z")
		if got := task(); got["start"] != nil || got["due"] == nil || got["evening"] != true {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}
		if !h.listed("Read chapter 3") {
			t.Errorf("encrypted=%v: not back in Today:\n%s", encrypted, h.screen())
		}

		// Found with search, a parked task says so, and n brings it back
		// with no date.
		h.selectTask("Read chapter 3")
		h.key("n", "/", "chapter", "enter")
		h.selectTask("Read chapter 3")
		if row := h.rowOf("Read chapter 3"); !strings.Contains(row, "◌ someday") {
			t.Errorf("encrypted=%v: the row doesn't say it's parked:\n%s", encrypted, row)
		}
		if got := h.model().activeKeys().Someday.Help().Desc; got != "not someday" {
			t.Errorf("encrypted=%v: n on a parked task is labelled %q", encrypted, got)
		}
		h.key("n")
		if got := task(); got["start"] != nil || got["due"] != nil {
			t.Errorf("encrypted=%v: after bringing it back: %v", encrypted, got)
		}
	}
}
