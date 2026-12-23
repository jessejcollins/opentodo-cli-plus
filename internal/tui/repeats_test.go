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

		// Every day, due today: it repeats tomorrow anyway.
		look("Water the plants")
		if offers("tomorrow") || !offers("skip") {
			t.Errorf("encrypted=%v: Water the plants: %q", encrypted, bar())
		}
		refused("Water the plants", "t", "“Water the plants” repeats tomorrow anyway: c completes it, K skips it")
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
		// Every day, one day late: it repeats today, so not T; t still
		// moves it.
		look("Water the plants")
		if offers("today") || !offers("tomorrow") {
			t.Errorf("encrypted=%v: Water the plants a day late: %q", encrypted, bar())
		}
		refused("Water the plants", "T", "“Water the plants” repeats today anyway")
		h.key("t")
		if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-03" {
			t.Errorf("encrypted=%v: t: Water the plants is due %s", encrypted, got)
		}
		h.key("ctrl+z")
		// Two days late, it catches up to tomorrow: T brings it to today.
		setDue("Water the plants", "2026-11-30")
		h.key("ctrl+r")
		look("Water the plants")
		if !offers("today") {
			t.Errorf("encrypted=%v: Water the plants two days late: %q", encrypted, bar())
		}
		h.key("T")
		if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-02" {
			t.Errorf("encrypted=%v: T: Water the plants is due %s", encrypted, got)
		}
		setDue("Water the plants", "2026-12-01")
		h.key("ctrl+r")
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
		if s := h.screen(); !strings.Contains(s, "Moved 1 task to Today") || !strings.Contains(s, "“Water the plants” repeats today anyway") {
			t.Errorf("encrypted=%v: marked:\n%s", encrypted, s)
		}
	}
}

// When OpenTodo's date is a day ahead (a server on UTC, in the evening), c
// and K ask before they move an overdue daily task a day too far.
func TestTooFar(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		id, _ := h.srv.TaskByTitle("Water the plants")
		setDue := func(date string) {
			t.Helper()
			h.srv.SetTaskField(id, "due", map[string]any{"date": date})
			h.key("ctrl+r")
			h.selectTask("Water the plants")
			h.send(struct{}{}) // the harness selects without a message
		}
		asks := func(key, want string) {
			t.Helper()
			h.key(key)
			if h.model().mode != modeConfirmTooFar {
				t.Fatalf("encrypted=%v: %s didn't ask:\n%s", encrypted, key, h.screen())
			}
			if s := h.screen(); !strings.Contains(s, want) || !strings.Contains(s, tooFarWhy) {
				t.Errorf("encrypted=%v: %s: no %q:\n%s", encrypted, key, want, s)
			}
		}
		doesnt := func(key string) {
			t.Helper()
			h.key(key)
			if h.model().mode == modeConfirmTooFar {
				t.Fatalf("encrypted=%v: %s asked:\n%s", encrypted, key, h.screen())
			}
		}
		says := func(want string) {
			t.Helper()
			if s := h.screen(); !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: no %q:\n%s", encrypted, want, s)
			}
		}
		due := func(want string) {
			t.Helper()
			if got := dueDate(h.serverTask("Water the plants")); got != want {
				t.Errorf("encrypted=%v: Water the plants is due %s, want %s", encrypted, got, want)
			}
		}

		// The dates agree: c and K act at once, and a day late catches up to
		// today.
		setDue("2026-12-01")
		doesnt("K")
		due("2026-12-02")
		setDue("2026-12-01")
		doesnt("c")
		due("2026-12-02")

		h.srv.SetToday("2026-12-03")
		// A day late: it lands on Friday, not today. Any other key cancels.
		setDue("2026-12-01")
		asks("K", "Skipping “Water the plants” moves it to Friday, not today. Skip anyway?")
		if !strings.Contains(h.screen(), "skip anyway") {
			t.Errorf("encrypted=%v: K:\n%s", encrypted, h.screen())
		}
		h.key("n")
		due("2026-12-01")
		says("Skip canceled: T moves it to today")
		// y skips anyway.
		asks("K", "moves it to Friday")
		h.key("y")
		due("2026-12-04")
		// c asks the same.
		setDue("2026-12-01")
		asks("c", "Completing “Water the plants” moves it to Friday, not today. Complete anyway?")
		if !strings.Contains(h.screen(), "complete anyway") {
			t.Errorf("encrypted=%v: c:\n%s", encrypted, h.screen())
		}
		h.key("esc")
		due("2026-12-01")
		says("Complete canceled: after completing, T moves it to today")
		asks("c", "moves it to Friday")
		h.key("y")
		due("2026-12-04")
		// Two days late: Friday, not tomorrow.
		setDue("2026-11-30")
		asks("K", "Skipping “Water the plants” moves it to Friday, not tomorrow. Skip anyway?")
		h.key("esc")
		says("Skip canceled: t moves it to tomorrow")
		// Due today, it lands tomorrow as it should: no question.
		setDue("2026-12-02")
		doesnt("K")
		due("2026-12-03")

		// Marked, with one too far: asked once for all.
		setDue("2026-12-01")
		h.key("x")
		h.selectTask("Pay rent")
		h.key("x")
		asks("c", "Completing moves 1 of these a day too far. Complete anyway?")
		h.key("n")
		due("2026-12-01")
		says("Complete canceled")
		if dueDate(h.serverTask("Pay rent")) == "" || h.serverTask("Pay rent")["completed_at"] != nil {
			t.Errorf("encrypted=%v: Pay rent was completed", encrypted)
		}
	}
}
