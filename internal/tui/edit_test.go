package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// clearInput empties the prompt.
func (h *harness) clearInput() {
	for range len([]rune(h.model().input.Value())) {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
}

func TestEditReadsQuickAdd(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted) // today is Wednesday, Dec 2
		task := func() map[string]any { return h.serverTask("Buy milk") }

		// F2 opens the title; what is typed after it is read as in quick-add,
		// and the line under the prompt shows it.
		h.selectTask("Buy milk")
		h.key("f2")
		if got := h.model().input.Value(); got != "Buy milk" {
			t.Fatalf("encrypted=%v: prompt opens with %q", encrypted, got)
		}
		h.key(" tomorrow p1 @phone #Work ~deep +30m by fri")
		s := h.screen()
		for _, want := range []string{"→ Buy milk", "P1", "@phone", "#Work", "~deep", "+30m", "by Fri Dec 4", "change those too"} {
			if !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: preview lacks %q:\n%s", encrypted, want, s)
			}
		}
		writes := len(h.srv.Writes)
		h.key("enter")
		got := task()
		if got["due"].(map[string]any)["date"] != "2026-12-03" || got["priority"] != float64(1) || got["project_id"] != "p-0002" ||
			got["energy"] != "deep" || got["estimate_minutes"] != float64(30) || got["deadline"] != "2026-12-04" {
			t.Fatalf("encrypted=%v: on the server: %v", encrypted, got)
		}
		if l := h.labelsOf("Buy milk"); l != "errands,phone" {
			t.Errorf("encrypted=%v: labels %q: a typed label is added to the task's own", encrypted, l)
		}
		if encrypted {
			for _, w := range h.srv.Writes[writes:] {
				if strings.Contains(w, "Buy milk") || strings.Contains(w, `"phone"`) {
					t.Errorf("plaintext written: %s", w)
				}
			}
		}
		if s := h.screen(); !strings.Contains(s, "Updated “Buy milk”: Tomorrow, deadline Fri Dec 4, p1, ↯ deep, ◷ 30m, @phone, #Work") {
			t.Errorf("encrypted=%v: confirmation:\n%s", encrypted, s)
		}

		// One ctrl+z puts all of it back.
		h.key("ctrl+z")
		got = task()
		if got["due"].(map[string]any)["date"] != "2026-12-02" || got["priority"] == float64(1) || got["project_id"] != nil ||
			got["energy"] != nil || got["estimate_minutes"] != float64(15) || got["deadline"] != nil {
			t.Fatalf("encrypted=%v: after undo: %v", encrypted, got)
		}
		if l := h.labelsOf("Buy milk"); l != "errands" {
			t.Errorf("encrypted=%v: labels after undo %q", encrypted, l)
		}
	}
}

func TestEditRenamesAndChangesTogether(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Pay rent")
	h.key("f2")
	h.clearInput()
	h.key("Pay the rent p2")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") || !strings.Contains(s, "P2") {
		t.Fatalf("preview:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["priority"]; got != float64(2) {
		t.Fatalf("priority %v", got)
	}
	if s := h.screen(); !strings.Contains(s, "Updated and renamed “Pay the rent”: p2") {
		t.Errorf("confirmation:\n%s", s)
	}

	// With nothing left of the title, the title stays.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("p3")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") {
		t.Errorf("preview of a line with no title:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["priority"]; got != float64(3) {
		t.Fatalf("priority %v", got)
	}
	// Into a project shared with us, the new title is written as that
	// project needs it: in plaintext. Undo encrypts it again, back home.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("Pay the March rent #Family", "enter")
	_, raw := h.srv.TaskByTitle("Pay the March rent")
	if raw == nil || raw["project_id"] != "p-0003" {
		t.Fatalf("after moving to #Family: %v", raw)
	}
	if s := h.srv.Task(raw["id"].(string))["title"]; s != "Pay the March rent" {
		t.Errorf("title in a shared project is %q", s)
	}
	h.key("ctrl+z")
	got := h.serverTask("Pay the rent")
	if got["project_id"] != "p-0001" || h.srv.Task(got["id"].(string))["title"] == "Pay the rent" {
		t.Errorf("after undo: %v, stored title %v", got, h.srv.Task(got["id"].(string))["title"])
	}

	// Nothing typed that differs, or nothing that changes the task, writes nothing.
	writes := len(h.srv.Writes)
	h.selectTask("Pay the rent")
	h.key("f2", "enter", "f2", " p3", "enter")
	if len(h.srv.Writes) != writes {
		t.Errorf("wrote %v", h.srv.Writes[writes:])
	}
	if s := h.screen(); !strings.Contains(s, "Nothing to change in “Pay the rent”") {
		t.Errorf("no word that nothing changed:\n%s", s)
	}

	// A date alone, which quick-add would take for a title, keeps the
	// title too.
	h.selectTask("Pay the rent")
	h.key("f2")
	h.clearInput()
	h.key("fri")
	if s := h.screen(); !strings.Contains(s, "→ Pay the rent") {
		t.Errorf("preview of a date alone:\n%s", s)
	}
	h.key("enter")
	if got := h.serverTask("Pay the rent")["due"].(map[string]any)["date"]; got != "2026-12-04" {
		t.Fatalf("due %v", got)
	}

}

func TestEditMovesARepeatingTaskAsAWhole(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Water the plants")
	h.key("f2", " fri", "enter")
	got := h.serverTask("Water the plants")
	if got["due"].(map[string]any)["date"] != "2026-12-04" || got["recurrence"] != "every day" {
		t.Fatalf("series: %v", got)
	}
}
