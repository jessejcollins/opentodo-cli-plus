package tui

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// struck reports whether s has text drawn struck through (SGR 9).
var struckRe = regexp.MustCompile(`\x1b\[([0-9;:]*;)?9(;[0-9;:]*)?m`)

// rawRow is the title line of the task titled title, with its styles.
func (h *harness) rawRow(title string) string {
	h.t.Helper()
	for _, l := range strings.Split(h.m.View().Content, "\n") {
		if strings.Contains(ansi.Strip(l), title) {
			return l
		}
	}
	h.t.Fatalf("task %q not on screen:\n%s", title, h.screen())
	return ""
}

// showPending draws title's row with a change of kind on its way.
func (h *harness) showPending(title string, kind effect, label string, frame int) (plain, raw string) {
	h.t.Helper()
	m := h.model()
	id, _ := h.srv.TaskByTitle(title)
	m.pending = map[string]pendingRow{id: {kind: kind, label: label, since: time.Now()}}
	m.frame = frame
	m.rebuild()
	h.m = m
	return strings.Split(h.rowOf(title), "\n")[0], h.rawRow(title)
}

func TestRowEffects(t *testing.T) {
	h := newHarness(t, false)

	// A completion keeps its look: a tick, and the title struck through.
	plain, raw := h.showPending("Buy milk", effDone, "✓ done", 0)
	if !strings.Contains(plain, "✓  Buy milk") || !strings.Contains(plain, "✓ done") || !struckRe.MatchString(raw) {
		t.Errorf("done: %q", plain)
	}

	// A move dims the title, without striking it, and the chevrons grow one
	// at a time, a quarter of a second each, then stay until the task moves.
	for frame, want := range map[int]string{0: ">   Tomorrow", 2: ">   Tomorrow", 3: ">>  Tomorrow", 6: ">>> Tomorrow", 30: ">>> Tomorrow"} {
		plain, raw = h.showPending("Buy milk", effMove, "Tomorrow", frame)
		if !strings.Contains(plain, want) || strings.Contains(plain, "✓") || struckRe.MatchString(raw) {
			t.Errorf("move, frame %d: %q", frame, plain)
		}
	}

	// A change in place leaves the title alone and shows the new value.
	plain, raw = h.showPending("Buy milk", effEdit, "p2", 0)
	if !strings.Contains(plain, "○  Buy milk") || !strings.Contains(plain, "p2") || struckRe.MatchString(raw) {
		t.Errorf("edit: %q", plain)
	}

	// A deletion is a red cross, the title struck through.
	plain, raw = h.showPending("Buy milk", effDelete, "✗ deleting", 0)
	if !strings.Contains(plain, "✗  Buy milk") || !strings.Contains(plain, "✗ deleting") || !struckRe.MatchString(raw) {
		t.Errorf("delete: %q", plain)
	}
}

func TestEachChangeHasItsEffect(t *testing.T) {
	// Long enough that the list isn't drawn again during the test: each row
	// keeps its effect.
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{EffectTime: time.Hour})
	kindOf := func(title string) (effect, string) {
		id, _ := h.srv.TaskByTitle(title)
		p, ok := h.model().pending[id]
		if !ok {
			t.Fatalf("%q has no effect:\n%s", title, h.screen())
		}
		return p.kind, p.label
	}
	for _, c := range []struct {
		title string
		keys  []string
		kind  effect
		label string
	}{
		{"Buy milk", []string{"t"}, effMove, "Tomorrow"},
		{"Pay rent", []string{"2"}, effEdit, "p2"},
		{"Water the plants", []string{"K"}, effMove, "↷ next"},
		{"Read chapter 3", []string{"E"}, effMove, "☀ today"},
		{"Email Sam about the offsite", []string{"c"}, effDone, "✓ done"},
		{"Standup notes", []string{"e", "15m", "enter"}, effEdit, "◷ 15m"},
	} {
		h.selectTask(c.title)
		h.key(c.keys...)
		if kind, label := kindOf(c.title); kind != c.kind || label != c.label {
			t.Errorf("%s on %q: effect %d %q, want %d %q", c.keys, c.title, kind, label, c.kind, c.label)
		}
	}
	// The server has every change already; the list waits for the effects.
	if due := h.serverTask("Buy milk")["due"].(map[string]any)["date"]; due != "2026-12-03" {
		t.Errorf("Buy milk on the server: %v", due)
	}
	if !h.listed("Buy milk") || !strings.Contains(h.rowOf("Buy milk"), "Tomorrow") {
		t.Errorf("the moved task left before its effect was seen:\n%s", h.screen())
	}
}

func TestTheListMovesOnAfterTheEffect(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{EffectTime: 40 * time.Millisecond})
	h.selectTask("Buy milk")
	h.key("t")
	if h.listed("Buy milk") {
		t.Errorf("Buy milk still in Today after its effect:\n%s", h.screen())
	}
	if len(h.model().pending) != 0 {
		t.Errorf("effects left behind: %v", h.model().pending)
	}
}

func TestAChangeInPlaceDoesNotWait(t *testing.T) {
	// A change in place is drawn at once, so the next key on the same task
	// works straight away: 2 then D y deletes it.
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{EffectTime: time.Hour})
	h.selectTask("Pay rent")
	h.key("2")
	if len(h.model().pending) != 0 {
		t.Fatalf("still pending: %v", h.model().pending)
	}
	h.selectTask("Pay rent")
	h.key("delete", "y")
	if h.serverTask("Pay rent")["deleted_at"] == nil {
		t.Errorf("the delete after a change in place was ignored")
	}
}
