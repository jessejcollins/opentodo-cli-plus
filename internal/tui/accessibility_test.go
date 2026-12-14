package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// With the accessibility setting on, a priority is written out, so it can be
// told without its color.
func TestAccessibilityWritesPrioritiesOut(t *testing.T) {
	var saved []string
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{SaveSetting: func(k string, v any) error {
		saved = append(saved, fmt.Sprint(k, "=", v))
		return nil
	}})
	h.selectTask("Buy milk")
	h.key("2")
	if s := h.screen(); !strings.Contains(s, "○  Buy milk") || strings.Contains(s, "p2  Buy milk") {
		t.Fatalf("by default:\n%s", s)
	}
	h.key(",", "down")
	if s := h.screen(); !strings.Contains(s, "Accessibility   off") {
		t.Errorf("the settings:\n%s", s)
	}
	// It applies at once, with the settings still open.
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "Accessibility   on") || !strings.Contains(s, "p2  Buy milk") || strings.Contains(s, "○  ") {
		t.Errorf("turned on:\n%s", s)
	}
	h.key("esc")

	// Every mark is as wide, so the titles line up.
	column := func(title string) int {
		for _, l := range strings.Split(h.screen(), "\n") {
			if i := strings.Index(l, title); i >= 0 {
				return len([]rune(l[:i]))
			}
		}
		t.Fatalf("%q isn't on the screen:\n%s", title, h.screen())
		return 0
	}
	at := column("Buy milk")
	h.key("x")
	if s := h.screen(); !strings.Contains(s, "●   Buy milk") || column("Buy milk") != at || column("Standup notes") != at {
		t.Errorf("a marked task:\n%s", s)
	}
	h.key("esc")

	// The details and the subtasks too, and compact rows.
	h.key("gu")
	h.selectTask("Plan the trip")
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "p4 ") || strings.Contains(s, "○ ") && !strings.Contains(s, "○ 0/") {
		t.Errorf("the details:\n%s", s)
	}
	h.key("enter", "V")
	if s := h.screen(); !strings.Contains(s, "p4  Plan the trip") {
		t.Errorf("a compact row:\n%s", s)
	}

	h.key(",", "space") // still selected
	if s := h.screen(); !strings.Contains(s, "Accessibility   off") || !strings.Contains(s, "○  Plan the trip") {
		t.Errorf("turned off:\n%s", s)
	}
	if got := strings.Join(saved, " "); got != "accessibility=true accessibility=false" {
		t.Errorf("saved %q", got)
	}
}

func TestAccessibilityFromTheConfig(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Accessibility: true,
		SaveSetting: func(string, any) error { return errors.New("disk full") }})
	if s := h.screen(); !strings.Contains(s, "p4  Buy milk") {
		t.Errorf("started without it:\n%s", s)
	}
	h.key(",", "down", "enter")
	if s := h.screen(); !strings.Contains(s, "couldn't be saved: disk full") || !strings.Contains(s, "○  Buy milk") {
		t.Errorf("a setting that isn't saved:\n%s", s)
	}
}
