package tui

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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

// press presses k and returns what otclip then does, not done yet.
func (h *harness) press(k string) tea.Cmd {
	msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
	if k == "enter" {
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	var cmd tea.Cmd
	h.m, cmd = h.m.Update(msg)
	return cmd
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
		last := len(c.keys) - 1
		h.key(c.keys[:last]...)
		cmd := h.press(c.keys[last]) // a change in place is over once it is saved
		if kind, label := kindOf(c.title); kind != c.kind || label != c.label {
			t.Errorf("%s on %q: effect %d %q, want %d %q", c.keys, c.title, kind, label, c.kind, c.label)
		}
		h.drain(cmd)
		if id, _ := h.srv.TaskByTitle(c.title); (h.model().pending[id].action == 0) != (c.kind == effEdit) {
			t.Errorf("%s on %q: saved, and its effect is %+v", c.keys, c.title, h.model().pending[id])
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

// seen has the effect of title's row on screen for long enough.
func (h *harness) seen(title string) {
	h.t.Helper()
	m := h.model()
	id, _ := h.srv.TaskByTitle(title)
	p, ok := m.pending[id]
	if !ok {
		h.t.Fatalf("%q has no effect", title)
	}
	p.since = time.Now().Add(-10 * time.Hour)
	m.pending[id] = p
	m.wake = time.Time{}
	h.m = m
	h.send(effectDoneMsg{})
}

// Each changed row goes once its own effect was seen, not when that of the last
// one was.
func TestQuickChangesDontWaitForEachOther(t *testing.T) {
	h := newHarnessWith(t, true, fakeserver.Options{}, Options{EffectTime: time.Hour})
	gen := h.model().loadGen
	h.selectTask("Buy milk")
	h.key("c")
	h.selectTask("Water the plants")
	h.key("K")
	h.selectTask("Email Sam about the offsite")
	h.key("delete", "y")
	if n := h.model().loadGen - gen; n != 0 {
		t.Errorf("loaded %d times before an effect was seen", n)
	}

	h.seen("Buy milk")
	if h.listed("Buy milk") {
		t.Errorf("the first one is still there:\n%s", h.screen())
	}
	// The others changed on the server too, and are still shown as they were.
	if row := h.rowOf("Water the plants"); !strings.Contains(row, "↷ next") {
		t.Errorf("skipped: %q", row)
	}
	if row := h.rowOf("Email Sam about the offsite"); !strings.Contains(row, "✗ deleting") {
		t.Errorf("deleted: %q", row)
	}
	h.seen("Email Sam about the offsite")
	h.seen("Water the plants")
	if h.listed("Water the plants") || h.listed("Email Sam about the offsite") || len(h.model().pending) > 0 {
		t.Errorf("left behind: %v\n%s", h.model().pending, h.screen())
	}
	if n := h.model().loadGen - gen; n != 3 {
		t.Errorf("loaded %d times for three rows", n)
	}
}

// The list is the whole account: however many changes are made, one load runs at
// a time, and one more follows it for all of them.
func TestOneLoadAtATime(t *testing.T) {
	h := newHarness(t, false)
	m := h.model()
	load := m.load()
	h.m = m
	old := load() // the list as it was before the changes
	gen := h.model().loadGen
	for _, title := range []string{"Buy milk", "Water the plants", "Email Sam about the offsite"} {
		h.selectTask(title)
		msg := h.press("c")()
		if b, ok := msg.(tea.BatchMsg); ok {
			msg = b[0]() // the change; then what is asked about the next row
		}
		if done, ok := msg.(actionMsg); !ok || done.err != nil {
			t.Fatalf("c on %q: %+v", title, msg)
		}
		h.m, _ = h.m.Update(msg)
	}
	if n := h.model().loadGen - gen; n != 0 {
		t.Errorf("%d more loads while one was on its way", n)
	}

	// The old list doesn't bring back what was completed since.
	var next tea.Cmd
	h.m, next = h.m.Update(old)
	if row := h.rowOf("Buy milk"); !strings.Contains(row, "✓ done") {
		t.Errorf("after the old list: %q", row)
	}
	h.drain(next)
	if h.listed("Buy milk") || h.listed("Water the plants") || h.listed("Email Sam about the offsite") || len(h.model().pending) > 0 {
		t.Errorf("after the new list: %v\n%s", h.model().pending, h.screen())
	}
	if n := h.model().loadGen - gen; n != 1 {
		t.Errorf("%d loads for three changes, want 1", n)
	}
}

// A load that fails is tried again for what was saved since it began.
func TestAFailedLoadLeavesNoRowBehind(t *testing.T) {
	h := newHarness(t, false)
	m := h.model()
	m.load() // on its way, and then it fails
	h.m = m
	h.selectTask("Buy milk")
	h.m, _ = h.m.Update(h.press("c")())
	if _, ok := h.model().pending[h.serverTask("Buy milk")["id"].(string)]; !ok {
		t.Fatal("no effect")
	}
	h.send(loadedMsg{gen: h.model().loadGen, err: errors.New("no connection")})
	if h.listed("Buy milk") || len(h.model().pending) > 0 {
		t.Errorf("left behind: %v\n%s", h.model().pending, h.screen())
	}
	// With nothing new, it isn't tried over and over.
	gen := h.model().loadGen
	h.send(loadedMsg{gen: gen, err: errors.New("no connection")})
	if n := h.model().loadGen - gen; n != 0 {
		t.Errorf("%d more loads after one that failed", n)
	}
}
