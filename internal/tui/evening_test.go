package tui

import (
	"strings"
	"testing"
)

func TestEvening(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		task := func(title string) map[string]any { return h.serverTask(title) }

		// E puts a task due today in This Evening, and ctrl+z takes it out again.
		h.selectTask("Buy milk")
		if got := h.model().activeKeys().Evening.Help().Desc; got != "evening" {
			t.Errorf("encrypted=%v: E is labeled %q", encrypted, got)
		}
		writes := len(h.srv.Writes)
		h.key("E")
		if got := task("Buy milk"); got["evening"] != true || got["due"].(map[string]any)["date"] != "2026-12-02" {
			t.Fatalf("encrypted=%v: on the server: %v", encrypted, got)
		}
		if g := h.groupOf("Buy milk"); g != "evening" {
			t.Errorf("encrypted=%v: listed in %q:\n%s", encrypted, g, h.screen())
		}
		if s := h.screen(); !strings.Contains(s, "Put “Buy milk” in This Evening") || strings.Contains(h.rowOf("Buy milk"), "☾") {
			t.Errorf("encrypted=%v: confirmation, or a mark the group already says:\n%s", encrypted, s)
		}
		if encrypted && strings.Contains(h.srv.Writes[writes], "Buy milk") {
			t.Errorf("plaintext written: %s", h.srv.Writes[writes])
		}
		h.key("ctrl+z")
		if got := task("Buy milk")["evening"]; got != false {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}

		// On a task in This Evening, E takes it out.
		h.selectTask("Read chapter 3")
		if got := h.model().activeKeys().Evening.Help().Desc; got != "not evening" {
			t.Errorf("encrypted=%v: E on an evening task is labeled %q", encrypted, got)
		}
		h.key("E")
		if got := task("Read chapter 3")["evening"]; got != false {
			t.Fatalf("encrypted=%v: Read chapter 3 evening = %v", encrypted, got)
		}
		if g := h.groupOf("Read chapter 3"); g == "evening" {
			t.Errorf("encrypted=%v: still in This Evening:\n%s", encrypted, h.screen())
		}

		// A task due another day keeps its day and time, and says so on its row.
		h.key("tab")
		h.selectTask("Dentist appointment")
		h.key("E")
		due := task("Dentist appointment")["due"].(map[string]any)
		if task("Dentist appointment")["evening"] != true || due["date"] != "2026-12-03" || due["time"] != "14:00" {
			t.Fatalf("encrypted=%v: dentist: %v", encrypted, task("Dentist appointment"))
		}
		if row := h.rowOf("Dentist appointment"); !strings.Contains(row, "☾ evening") {
			t.Errorf("encrypted=%v: row lacks the mark:\n%s", encrypted, row)
		}
		if s := h.screen(); !strings.Contains(s, "Put “Dentist appointment” in This Evening, for its day") {
			t.Errorf("encrypted=%v: confirmation:\n%s", encrypted, s)
		}
	}
}

func TestEveningFromQuickAdd(t *testing.T) {
	h := newHarness(t, true) // encrypted: the line is read on this machine
	h.key("tab", "q", "Call Ana tonight at 8pm")
	if s := h.screen(); !strings.Contains(s, "→ Call Ana") || !strings.Contains(s, "This Evening") {
		t.Fatalf("no preview of the evening:\n%s", s)
	}
	h.key("enter")
	got := h.serverTask("Call Ana")
	if got["evening"] != true || got["due"].(map[string]any)["date"] != "2026-12-02" || got["due"].(map[string]any)["time"] != "20:00" {
		t.Fatalf("on the server: %v", got)
	}
}

// E on an overdue task brings it to today first, into tonight's group, and
// one undo puts it back on its old day.
func TestEveningOverdue(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		due := func(title string) map[string]any { return h.serverTask(title)["due"].(map[string]any) }
		h.selectTask("Pay rent") // due Monday
		if g := h.groupOf("Pay rent"); g != "overdue" {
			t.Fatalf("encrypted=%v: Pay rent is in %q", encrypted, g)
		}
		h.key("E")
		if got := h.serverTask("Pay rent"); got["evening"] != true || due("Pay rent")["date"] != "2026-12-02" {
			t.Fatalf("encrypted=%v: on the server: %v", encrypted, got)
		}
		if g := h.groupOf("Pay rent"); g != "evening" {
			t.Errorf("encrypted=%v: listed in %q:\n%s", encrypted, g, h.screen())
		}
		if s := h.screen(); !strings.Contains(s, "Moved “Pay rent” to Today, in This Evening") {
			t.Errorf("encrypted=%v: confirmation:\n%s", encrypted, s)
		}
		h.key("ctrl+z")
		if got := h.serverTask("Pay rent"); got["evening"] != false || due("Pay rent")["date"] != "2026-11-30" {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}
		if g := h.groupOf("Pay rent"); g != "overdue" {
			t.Errorf("encrypted=%v: after undo, listed in %q", encrypted, g)
		}

		// A repeating task repeats from today, and keeps its time.
		id, _ := h.srv.TaskByTitle("Standup notes")
		h.srv.SetTaskField(id, "due", map[string]any{"date": "2026-12-01", "time": "09:30"})
		h.key("ctrl+r")
		h.selectTask("Standup notes")
		h.key("E")
		if d := due("Standup notes"); d["date"] != "2026-12-02" || d["time"] != "09:30" || h.serverTask("Standup notes")["evening"] != true {
			t.Fatalf("encrypted=%v: Standup notes: %v", encrypted, h.serverTask("Standup notes"))
		}
		if s := h.screen(); !strings.Contains(s, "Moved “Standup notes” to Today, in This Evening, and it repeats from there") {
			t.Errorf("encrypted=%v: confirmation:\n%s", encrypted, s)
		}
	}
}
