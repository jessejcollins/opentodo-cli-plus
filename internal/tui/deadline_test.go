package tui

import (
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

func TestDeadline(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		deadline := func(title string) any { return h.serverTask(title)["deadline"] }
		dueOf := func(title string) any { return h.serverTask(title)["due"].(map[string]any)["date"] }

		// d asks for a day, and shows how it reads as it is typed.
		h.selectTask("Buy milk")
		h.key("d", "fri")
		if s := h.screen(); !strings.Contains(s, "“Buy milk” is due by") || !strings.Contains(s, "→ Fri Dec 4") {
			t.Fatalf("encrypted=%v: prompt:\n%s", encrypted, s)
		}
		h.key("enter")
		if got := deadline("Buy milk"); got != "2026-12-04" {
			t.Fatalf("encrypted=%v: deadline on the server is %v", encrypted, got)
		}
		// The day it is planned for stays.
		if got := dueOf("Buy milk"); got != "2026-12-02" {
			t.Errorf("encrypted=%v: the due date moved to %v", encrypted, got)
		}
		if s := h.screen(); !strings.Contains(h.rowOf("Buy milk"), "⚑ due Dec 4") || !strings.Contains(s, "“Buy milk” is due by Fri Dec 4") {
			t.Errorf("encrypted=%v: row or confirmation missing:\n%s", encrypted, s)
		}

		// The prompt names the deadline the task has; another day replaces it.
		h.selectTask("Buy milk")
		h.key("d")
		if s := h.screen(); !strings.Contains(s, "now Fri Dec 4 · none removes it") || h.model().input.Value() != "" {
			t.Fatalf("encrypted=%v: prompt for a task with a deadline:\n%s", encrypted, s)
		}
		h.key("12-24", "enter")
		if got := deadline("Buy milk"); got != "2026-12-24" {
			t.Fatalf("encrypted=%v: after 12-24: %v", encrypted, got)
		}
		// ctrl+z puts the old one back.
		h.key("ctrl+z")
		if got := deadline("Buy milk"); got != "2026-12-04" {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}

		// none removes it: the server gets null, and never the title.
		writes := len(h.srv.Writes)
		h.selectTask("Buy milk")
		h.key("d", "none")
		if s := h.screen(); !strings.Contains(s, "→ no deadline") {
			t.Errorf("encrypted=%v: no preview of removing it:\n%s", encrypted, s)
		}
		h.key("enter")
		if got, ok := h.serverTask("Buy milk")["deadline"]; !ok || got != nil {
			t.Fatalf("encrypted=%v: after none: %v", encrypted, got)
		}
		if len(h.srv.Writes) != writes+1 || !strings.Contains(h.srv.Writes[writes], `"deadline":null`) ||
			strings.Contains(h.srv.Writes[writes], "Buy milk") {
			t.Errorf("encrypted=%v: wrote %v", encrypted, h.srv.Writes[writes:])
		}
		if s := h.screen(); strings.Contains(h.rowOf("Buy milk"), "⚑") || !strings.Contains(s, "No deadline for “Buy milk”") {
			t.Errorf("encrypted=%v: after none:\n%s", encrypted, s)
		}
		h.key("ctrl+z")
		if got := deadline("Buy milk"); got != "2026-12-04" {
			t.Fatalf("encrypted=%v: undo of none: %v", encrypted, got)
		}

		// What isn't a day is refused and changes nothing.
		writes = len(h.srv.Writes)
		h.selectTask("Buy milk")
		h.key("d", "soon")
		if s := h.screen(); !strings.Contains(s, "→ not a day") {
			t.Errorf("encrypted=%v: typing soon shows no reason:\n%s", encrypted, s)
		}
		h.key("enter")
		if s := h.screen(); !strings.Contains(s, "“soon” is not a day") || h.model().mode != modeNormal {
			t.Errorf("encrypted=%v: soon wasn't refused:\n%s", encrypted, s)
		}
		// The same day again, esc, and an empty line write nothing either.
		h.key("d", "2026-12-04", "enter", "d", "sat", "esc", "d", "enter")
		if len(h.srv.Writes) != writes || deadline("Buy milk") != "2026-12-04" {
			t.Errorf("encrypted=%v: wrote %v, deadline %v", encrypted, h.srv.Writes[writes:], deadline("Buy milk"))
		}

		// A deadline is not a plan: a task in the Inbox stays there until
		// the day comes.
		h.key("shift+tab")
		h.selectTask("Someday idea")
		h.key("d", "+5", "enter")
		if got := deadline("Someday idea"); got != "2026-12-07" {
			t.Fatalf("encrypted=%v: Inbox task's deadline: %v", encrypted, got)
		}
		if !agenda.IsInboxGroup(h.groupOf("Someday idea")) || !strings.Contains(h.rowOf("Someday idea"), "⚑ due Dec 7") {
			t.Errorf("encrypted=%v: the Inbox after a deadline:\n%s", encrypted, h.screen())
		}
	}
}

func TestDeadlineFromQuickAdd(t *testing.T) {
	h := newHarness(t, true) // encrypted: the line is read on this machine
	h.key("q", "Send the report tomorrow by fri")
	if s := h.screen(); !strings.Contains(s, "→ Send the report") || !strings.Contains(s, "by Fri Dec 4") {
		t.Fatalf("no preview of the deadline:\n%s", s)
	}
	h.key("enter")
	task := h.serverTask("Send the report")
	if task["deadline"] != "2026-12-04" || task["due"].(map[string]any)["date"] != "2026-12-03" {
		t.Fatalf("on the server: deadline %v, due %v", task["deadline"], task["due"])
	}

	// With a deadline and no date, a task added in Today isn't given today.
	h.key("q", "Renew the insurance by 12-31", "enter")
	task = h.serverTask("Renew the insurance")
	if task["deadline"] != "2026-12-31" || task["due"] != nil {
		t.Fatalf("on the server: deadline %v, due %v", task["deadline"], task["due"])
	}
	if s := h.screen(); !strings.Contains(s, "Added “Renew the insurance” · the Inbox") {
		t.Errorf("no word on where it went:\n%s", s)
	}
}
