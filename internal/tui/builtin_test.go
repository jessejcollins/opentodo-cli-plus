package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/filter"
)

// Every built-in view's query is one that otclip reads and can work out.
func TestBuiltInQueries(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range builtInViews {
		q, err := filter.Parse(v.query)
		if err != nil {
			t.Errorf("%s: %q: %v", v.name, v.query, err)
			continue
		}
		if un := q.Unsupported(); len(un) > 0 {
			t.Errorf("%s: %q uses %v", v.name, v.query, un)
		}
		if seen[v.id] || seen[v.name] {
			t.Errorf("%s (%s) is there twice", v.name, v.id)
		}
		seen[v.id], seen[v.name] = true, true
	}
}

// g V lists otclip's own views, and enter opens one like a saved view.
func TestBuiltInViews(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		set := func(title, field string, v any) {
			t.Helper()
			id, _ := h.srv.TaskByTitle(title)
			if id == "" {
				t.Fatalf("no task %q", title)
			}
			h.srv.SetTaskField(id, field, v)
		}
		under := func(title, parent string) {
			t.Helper()
			id, _ := h.srv.TaskByTitle(parent)
			set(title, "parent_id", id)
		}
		set("Email Sam about the offsite", "energy", "deep")
		set("Book a hotel", "energy", "deep") // a subtask: listed in none
		set("Dentist appointment", "energy", "medium")
		set("Buy milk", "energy", "low")
		set("Renew passport", "energy", "minimal")
		under("Someday idea", "Weekly review")
		set("Weekly review", "reopen_subtasks", true)
		under("Book flights", "Water the plants")
		under("Read chapter 3", "Standup notes")
		set("Standup notes", "habit", true) // a habit can't reopen its subtasks
		h.key("ctrl+r")

		titles := func() []string {
			var out []string
			for _, l := range h.model().lines {
				if l.kind == lineTask {
					out = append(out, l.task.Title)
				}
			}
			slices.Sort(out)
			return out
		}
		want := map[string][]string{
			"Priority 1":               {"Pay rent"},
			"Priority 2":               {"Email Sam about the offsite", "Renew passport"},
			"Priority 3":               {"Dentist appointment"},
			"Priority 4 (no priority)": {"Buy milk", "Learn the cello", "Plan the trip", "Standup notes", "Water the plants", "Weekly review"},
			"Energy: deep":             {"Email Sam about the offsite"},
			"Energy: medium":           {"Dentist appointment"},
			"Energy: low":              {"Buy milk"},
			"Energy: minimal":          {"Renew passport"},
			"No energy": {"Learn the cello", "Pay rent", "Plan the trip", "Standup notes", "Water the plants",
				"Weekly review"},
			"No due date": {"Learn the cello"},
			"No estimate": {"Dentist appointment", "Email Sam about the offsite", "Learn the cello", "Pay rent", "Plan the trip",
				"Renew passport", "Standup notes", "Water the plants", "Weekly review"},
			"Repeating": {"Standup notes", "Water the plants", "Weekly review"},
			"Not repeating": {"Buy milk", "Dentist appointment", "Email Sam about the offsite", "Learn the cello", "Pay rent",
				"Plan the trip", "Renew passport"},
			"Subtasks reopen on repeat":    {"Weekly review"},
			"Subtasks stay done on repeat": {"Water the plants"},
		}
		h.key("gV")
		m := h.model()
		if m.mode != modePickView || m.pickKind != pickBuiltIn || !strings.Contains(h.screen(), "▤ Built-in views") ||
			strings.Contains(h.screen(), "views are made in OpenTodo") {
			t.Fatalf("encrypted=%v: g V:\n%s", encrypted, h.screen())
		}
		if len(m.picks) != len(want) {
			t.Errorf("encrypted=%v: %d views, want %d", encrypted, len(m.picks), len(want))
		}
		h.key("esc")
		for i, p := range m.picks {
			h.key("gV")
			for range i - h.model().pickSel {
				h.key("down")
			}
			h.key("enter")
			if got := titles(); !slices.Equal(got, want[p.name]) || slices.Contains(got, "Book a hotel") {
				t.Errorf("encrypted=%v: %s lists %q, want %q", encrypted, p.name, got, want[p.name])
			}
			if p.count != len(want[p.name]) {
				t.Errorf("encrypted=%v: %s counts %d, want %d", encrypted, p.name, p.count, len(want[p.name]))
			}
			if header := strings.SplitN(h.screen(), "\n", 3)[1]; !strings.Contains(header, p.name) {
				t.Errorf("encrypted=%v: header: %s", encrypted, header)
			}
		}

		// A change that ends the match takes the task out, and undo brings
		// it back.
		h.selectTask("Water the plants")
		h.key("o")
		if len(titles()) != 0 || !strings.Contains(h.screen(), "No task matches this view") {
			t.Errorf("encrypted=%v: still listed after o:\n%s", encrypted, h.screen())
		}
		h.key("ctrl+z")
		if !h.listed("Water the plants") {
			t.Errorf("encrypted=%v: undo didn't bring it back:\n%s", encrypted, h.screen())
		}

		// By day, as in a label's list; by project when there is no date.
		h.key("gV", "priority 2", "enter")
		if a, b := h.groupOf("Email Sam about the offsite"), h.groupOf("Renew passport"); a != "builtin:2026-12-02" || b != "builtin:2026-12-07" {
			t.Errorf("encrypted=%v: Priority 2's groups: %q, %q", encrypted, a, b)
		}
		h.selectTask("Email Sam about the offsite")
		h.key("t")
		if g := h.groupOf("Email Sam about the offsite"); g != "builtin:2026-12-02" { // its deadline is today
			t.Errorf("encrypted=%v: moved to %q", encrypted, g)
		}
		h.key("gV", "no due", "enter")
		if g := h.groupOf("Learn the cello"); g != "undated:" {
			t.Errorf("encrypted=%v: Learn the cello is in %q", encrypted, g)
		}
		h.selectTask("Learn the cello")
		h.key("t")
		if h.listed("Learn the cello") {
			t.Errorf("encrypted=%v: it has a date and is still listed:\n%s", encrypted, h.screen())
		}
		h.key("esc")
		if m := h.model(); m.viewOn || m.view != viewToday {
			t.Errorf("encrypted=%v: esc didn't go back to Today", encrypted)
		}
		// Saved views are apart.
		h.key("gv")
		if s := h.screen(); strings.Contains(s, "Priority 1") || !strings.Contains(s, "This week") {
			t.Errorf("encrypted=%v: g v:\n%s", encrypted, s)
		}
	}
}
