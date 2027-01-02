package tui

import (
	"strings"
	"testing"
)

func TestEnergy(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.selectTask("Buy milk")

		// E offers the levels, on None for a task without one.
		h.key("Y")
		s := h.screen()
		for _, want := range []string{"Energy of “Buy milk”", "Deep", "Medium", "Low", "✓  n  None"} {
			if !strings.Contains(s, want) {
				t.Fatalf("encrypted=%v: picker lacks %q:\n%s", encrypted, want, s)
			}
		}
		// A level's letter sets it at once; the row and the details show it.
		h.key("d")
		if got := h.serverTask("Buy milk")["energy"]; got != "deep" {
			t.Fatalf("encrypted=%v: energy on the server is %v", encrypted, got)
		}
		if s := h.screen(); !strings.Contains(s, "↯ deep") || !strings.Contains(s, "Energy of “Buy milk”: deep") {
			t.Errorf("encrypted=%v: row or confirmation missing:\n%s", encrypted, s)
		}
		h.key("enter")
		if s := h.screen(); !strings.Contains(s, "Energy    deep") {
			t.Errorf("encrypted=%v: details lack the energy:\n%s", encrypted, s)
		}
		h.key("enter")

		// The picker opens on the level the task has; ↓ and enter choose.
		h.key("Y")
		if s := h.screen(); !strings.Contains(s, "✓  d  Deep") {
			t.Fatalf("encrypted=%v: current level not ticked:\n%s", encrypted, s)
		}
		h.key("j", "enter")
		if got := h.serverTask("Buy milk")["energy"]; got != "medium" {
			t.Fatalf("encrypted=%v: after ↓ enter: %v", encrypted, got)
		}
		// ctrl+z puts the old level back.
		h.key("ctrl+z")
		if got := h.serverTask("Buy milk")["energy"]; got != "deep" {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}
		// None clears it: the server gets null, and the row loses the mark.
		h.key("Y", "n")
		if got, ok := h.serverTask("Buy milk")["energy"]; !ok || got != nil {
			t.Fatalf("encrypted=%v: after clearing: %v (set %v)", encrypted, got, ok)
		}
		if s := h.screen(); strings.Contains(s, "↯") {
			t.Errorf("encrypted=%v: the mark stayed:\n%s", encrypted, s)
		}
		// Choosing what it already has changes nothing; esc leaves it alone.
		writes := len(h.srv.Writes)
		h.key("Y", "n", "Y", "esc", "Y", "l")
		h.key("Y", "l", "Y", "Y")
		if len(h.srv.Writes) != writes+1 || h.serverTask("Buy milk")["energy"] != "low" || h.model().mode != modeNormal {
			t.Errorf("encrypted=%v: wrote %v, mode %v", encrypted, h.srv.Writes[writes:], h.model().mode)
		}
		// Energy is not content: it is never encrypted, and no title goes with it.
		for _, w := range h.srv.Writes[writes:] {
			if strings.Contains(w, "Buy milk") || !strings.Contains(w, `"energy":"low"`) {
				t.Errorf("encrypted=%v: unexpected write %s", encrypted, w)
			}
		}
	}
}

func TestEnergyFromQuickAddAndInAView(t *testing.T) {
	h := newHarness(t, true) // encrypted: the line is read on this machine
	h.key("q", "Draft the proposal ~deep")
	if s := h.screen(); !strings.Contains(s, "~deep") || !strings.Contains(s, "Draft the proposal") {
		t.Fatalf("no preview of the energy:\n%s", h.screen())
	}
	h.key("enter")
	if got := h.serverTask("Draft the proposal")["energy"]; got != "deep" {
		t.Fatalf("quick-add energy on the server: %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "↯ deep") {
		t.Errorf("the new task's row lacks its energy:\n%s", s)
	}
	// A saved view that filters by energy follows the change.
	h.srv.AddView("Easy wins", "energy: low", nil)
	h.selectTask("Buy milk")
	h.key("Y", "l", "ctrl+r", "gv", "easy", "enter")
	if !h.model().viewOn || !h.listed("Buy milk") || h.listed("Draft the proposal") {
		t.Errorf("energy: low lists:\n%s", h.screen())
	}
}

// The level below Low, which OpenTodo lets people name themselves, is shown,
// set, cleared and filtered by like the others.
func TestMinimalEnergy(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		id, _ := h.srv.TaskByTitle("Buy milk")
		h.srv.SetTaskField(id, "energy", "minimal")
		h.srv.AddView("Hard days", "energy: minimal", nil)
		h.key("ctrl+r")
		if row := h.rowOf("Buy milk"); !strings.Contains(row, "↯ minimal") {
			t.Errorf("encrypted=%v: the row: %q", encrypted, row)
		}
		h.selectTask("Buy milk")
		h.key("Y")
		if s := h.screen(); !strings.Contains(s, "✓  i  Minimal") {
			t.Errorf("encrypted=%v: the picker:\n%s", encrypted, s)
		}
		h.key("n")
		if got := h.serverTask("Buy milk")["energy"]; got != nil {
			t.Errorf("encrypted=%v: cleared: %v", encrypted, got)
		}
		h.key("ctrl+z")
		if got := h.serverTask("Buy milk")["energy"]; got != "minimal" {
			t.Errorf("encrypted=%v: undone: %v", encrypted, got)
		}
		h.selectTask("Pay rent")
		h.key("Y", "i")
		if got := h.serverTask("Pay rent")["energy"]; got != "minimal" {
			t.Errorf("encrypted=%v: set: %v", encrypted, got)
		}
		h.key("gv", "hard", "enter")
		if !h.model().viewOn || !h.listed("Buy milk") || !h.listed("Pay rent") || h.listed("Standup notes") {
			t.Errorf("encrypted=%v: energy: minimal lists:\n%s", encrypted, h.screen())
		}
	}
}

// Deep energy is the red of P1 in every theme.
func TestDeepEnergyIsTheRedOfP1(t *testing.T) {
	defer applyTheme(theme)
	for _, th := range themes {
		applyTheme(th)
		if got, want := energyColor("deep"), prioColor[1].GetForeground(); got != want {
			t.Errorf("%s: deep is %v, P1 is %v", th.Name, got, want)
		}
	}
}
