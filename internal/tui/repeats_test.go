package tui

import (
	"strings"
	"testing"
)

// t and T don't move a repeating task to the day it repeats on anyway, and
// the bar doesn't offer them then.
func TestRepeatsAnyway(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		bar := func() string {
			s := strings.Split(strings.TrimRight(h.screen(), " \n"), "\n")
			return s[len(s)-1]
		}
		offers := func(what string) bool {
			return strings.Contains(bar(), " "+what+" ") || strings.HasSuffix(bar(), " "+what)
		}
		setDue := func(title, date string) {
			t.Helper()
			id, _ := h.srv.TaskByTitle(title)
			h.srv.SetTaskField(id, "due", map[string]any{"date": date})
		}
		// The harness selects without a message; any message asks.
		look := func(title string) {
			t.Helper()
			h.selectTask(title)
			h.send(struct{}{})
		}
		refused := func(title, key, want string) {
			t.Helper()
			before := dueDate(h.serverTask(title))
			h.selectTask(title)
			h.key(key)
			if got := dueDate(h.serverTask(title)); got != before {
				t.Errorf("encrypted=%v: %s moved %s to %s", encrypted, key, title, got)
			}
			if s := h.screen(); !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: %s on %s: no %q:\n%s", encrypted, key, title, want, s)
			}
		}

		// Every day, due today: never to tomorrow.
		look("Water the plants")
		if offers("tomorrow") || !offers("skip") {
			t.Errorf("encrypted=%v: Water the plants: %q", encrypted, bar())
		}
		refused("Water the plants", "t", "“Water the plants” repeats every day: c completes it, K skips it")
		// Every weekday, due Wednesday: it repeats tomorrow anyway.
		look("Standup notes")
		if offers("tomorrow") {
			t.Errorf("encrypted=%v: Standup notes: %q", encrypted, bar())
		}
		refused("Standup notes", "t", "“Standup notes” repeats tomorrow anyway")
		// Asked when t is pressed, if it isn't known yet.
		clear(h.model().datesAhead)
		refused("Standup notes", "t", "“Standup notes” repeats tomorrow anyway")
		// Not a repeating task: t as ever.
		look("Buy milk")
		if !offers("tomorrow") {
			t.Errorf("encrypted=%v: Buy milk: %q", encrypted, bar())
		}

		// Overdue since Tuesday, every weekday: it repeats today, so not T;
		// t still moves it.
		setDue("Standup notes", "2026-12-01")
		setDue("Water the plants", "2026-12-01")
		setDue("Weekly review", "2026-11-30") // every week: next on Monday
		h.key("ctrl+r")
		look("Standup notes")
		if offers("today") || !offers("tomorrow") {
			t.Errorf("encrypted=%v: overdue Standup notes: %q", encrypted, bar())
		}
		refused("Standup notes", "T", "“Standup notes” repeats today anyway")
		// Every day, overdue: neither.
		look("Water the plants")
		if offers("today") || offers("tomorrow") {
			t.Errorf("encrypted=%v: overdue Water the plants: %q", encrypted, bar())
		}
		refused("Water the plants", "T", "“Water the plants” repeats every day")
		refused("Water the plants", "t", "“Water the plants” repeats every day")
		// Every week, overdue: T brings it to today.
		look("Weekly review")
		if !offers("today") {
			t.Errorf("encrypted=%v: overdue Weekly review: %q", encrypted, bar())
		}
		h.key("T")
		if got := dueDate(h.serverTask("Weekly review")); got != "2026-12-02" {
			t.Errorf("encrypted=%v: Weekly review is due %s", encrypted, got)
		}
		h.selectTask("Standup notes")
		h.key("t")
		if got := dueDate(h.serverTask("Standup notes")); got != "2026-12-03" {
			t.Errorf("encrypted=%v: t: Standup notes is due %s", encrypted, got)
		}

		// Marked, the others move and the refusal is said.
		h.selectTask("Water the plants")
		h.key("x")
		h.selectTask("Pay rent")
		h.key("x", "T")
		if got := dueDate(h.serverTask("Pay rent")); got != "2026-12-02" || dueDate(h.serverTask("Water the plants")) != "2026-12-01" {
			t.Errorf("encrypted=%v: marked: Pay rent %s, Water the plants %s", encrypted, got, dueDate(h.serverTask("Water the plants")))
		}
		if s := h.screen(); !strings.Contains(s, "Moved 1 task to Today") || !strings.Contains(s, "“Water the plants” repeats every day") {
			t.Errorf("encrypted=%v: marked:\n%s", encrypted, s)
		}
	}
}
