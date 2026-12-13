package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEstimate(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		estimate := func(title string) any { return h.serverTask(title)["estimate_minutes"] }

		// d asks for a length, and shows how it reads as it is typed.
		h.selectTask("Pay rent")
		h.key("e", "1h30")
		if s := h.screen(); !strings.Contains(s, "Estimate of “Pay rent”") || !strings.Contains(s, "→ 1h30m") {
			t.Fatalf("encrypted=%v: prompt:\n%s", encrypted, s)
		}
		h.key("enter")
		if got := estimate("Pay rent"); got != float64(90) {
			t.Fatalf("encrypted=%v: estimate on the server is %v", encrypted, got)
		}
		if s := h.screen(); !strings.Contains(s, "◷ 1h30m") || !strings.Contains(s, "Estimate of “Pay rent”: 1h30m") {
			t.Errorf("encrypted=%v: row or confirmation missing:\n%s", encrypted, s)
		}

		// The prompt opens with the estimate the task has, ready to change.
		h.selectTask("Buy milk") // 15 minutes
		h.key("e")
		if got := h.model().input.Value(); got != "15m" {
			t.Fatalf("encrypted=%v: prompt opens with %q", encrypted, got)
		}
		for range 3 {
			h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		h.key("45", "enter")
		if got := estimate("Buy milk"); got != float64(45) {
			t.Fatalf("encrypted=%v: after typing 45: %v", encrypted, got)
		}
		// ctrl+z puts the old one back.
		h.key("ctrl+z")
		if got := estimate("Buy milk"); got != float64(15) {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}

		// none removes it: the server gets null, never 0.
		writes := len(h.srv.Writes)
		h.selectTask("Buy milk")
		h.key("e")
		for range 3 {
			h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		h.key("none")
		if s := h.screen(); !strings.Contains(s, "→ no estimate") {
			t.Errorf("encrypted=%v: no preview of removing it:\n%s", encrypted, s)
		}
		h.key("enter")
		if got, ok := h.serverTask("Buy milk")["estimate_minutes"]; !ok || got != nil {
			t.Fatalf("encrypted=%v: after none: %v", encrypted, got)
		}
		if len(h.srv.Writes) != writes+1 || !strings.Contains(h.srv.Writes[writes], `"estimate_minutes":null`) ||
			strings.Contains(h.srv.Writes[writes], "Buy milk") {
			t.Errorf("encrypted=%v: wrote %v", encrypted, h.srv.Writes[writes:])
		}

		// What isn't a length, or is too long, is refused and changes nothing.
		writes = len(h.srv.Writes)
		h.selectTask("Pay rent")
		for typed, why := range map[string]string{"soon": "not a length of time", "200h": "7 days at most"} {
			h.key("e")
			for range 5 {
				h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
			h.key(typed)
			if s := h.screen(); !strings.Contains(s, "→ ") || !strings.Contains(s, why) {
				t.Errorf("encrypted=%v: typing %q shows no reason:\n%s", encrypted, typed, s)
			}
			h.key("enter")
			if s := h.screen(); !strings.Contains(s, why) || h.model().mode != modeNormal {
				t.Errorf("encrypted=%v: %q wasn't refused:\n%s", encrypted, typed, s)
			}
		}
		// The same estimate again, esc, and an empty line write nothing either.
		h.key("e", "enter", "e", "esc", "e")
		for range 5 {
			h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		h.key("enter")
		if len(h.srv.Writes) != writes || estimate("Pay rent") != float64(90) {
			t.Errorf("encrypted=%v: wrote %v, estimate %v", encrypted, h.srv.Writes[writes:], estimate("Pay rent"))
		}
	}
}

func TestEstimateFromQuickAdd(t *testing.T) {
	h := newHarness(t, true) // encrypted: the line is read on this machine
	h.key("q", "Draft the proposal +1h30")
	if s := h.screen(); !strings.Contains(s, "+1h30") || !strings.Contains(s, "→ Draft the proposal") {
		t.Fatalf("no preview of the estimate:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Draft the proposal")["estimate_minutes"]; got != float64(90) {
		t.Fatalf("quick-add estimate on the server: %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "◷ 1h30m") {
		t.Errorf("the new task's row lacks its estimate:\n%s", s)
	}
}

// The estimate is on the title's line, between the repeat rule and the day
// and time.
func TestEstimateOnTheRow(t *testing.T) {
	h := newHarness(t, true)
	set := func(title string, minutes int) {
		t.Helper()
		id, _ := h.srv.TaskByTitle(title)
		if _, err := h.model().st.API.UpdateTask(context.Background(), id, map[string]any{"estimate_minutes": minutes}); err != nil {
			t.Fatal(err)
		}
	}
	set("Standup notes", 15)
	set("Water the plants", 10)
	set("Pay rent", 5)
	h.key("ctrl+r")
	check := func(title, want string) {
		t.Helper()
		for _, l := range strings.Split(h.screen(), "\n") {
			if strings.Contains(l, title) {
				if got := strings.TrimSpace(l); !strings.HasSuffix(got, want) {
					t.Errorf("row %q, want it to end in %q", got, want)
				}
				return
			}
		}
		t.Errorf("no row for %q:\n%s", title, h.screen())
	}
	check("Standup notes", "↻ every weekday  ◷ 15m  09:30")
	check("Water the plants", "↻ every day  ◷ 10m")
	check("Pay rent", "◷ 5m  Nov 30")
	check("Buy milk", "◷ 15m")
	h.key("V") // compact: one line, in the same order
	check("Standup notes", "↻ every weekday  ◷ 15m  09:30  #Work")
}
