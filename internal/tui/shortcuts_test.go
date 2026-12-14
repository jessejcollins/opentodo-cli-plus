package tui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func withKeys(t *testing.T, keys map[string][]string) *harness {
	t.Helper()
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Keys: keys})
	h.send(tea.WindowSizeMsg{Width: 200, Height: 50})
	return h
}

func TestParseKey(t *testing.T) {
	for in, want := range map[string]string{
		"e": "e", "E": "E", "F2": "f2", "f12": "f12", "Ctrl+E": "ctrl+e", "control+e": "ctrl+e", "shift+a": "A", "Shift+F5": "shift+f5",
		"alt+ctrl+x": "ctrl+alt+x", "ctrl+shift+X": "ctrl+shift+x", "del": "delete", "PgDn": "pgdown", " ": "space", "Space": "space",
		"+": "+", "ctrl++": "ctrl++", ",": ",", "é": "é", " x ": "x", "option+j": "alt+j", "↑": "up", "shift+down": "shift+down",
	} {
		if got, err := parseKey(in); err != nil || got != want {
			t.Errorf("parseKey(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ee", "f99", "hold+e", "ctrl+", "shift+1", "gg", "\x1b"} {
		if got, err := parseKey(bad); err == nil {
			t.Errorf("parseKey(%q) = %q", bad, got)
		}
	}
	// Every shortcut's own keys are written as otclip reads them.
	for _, s := range shortcuts {
		for _, k := range s.ownKeys() {
			if got, err := parseKey(k); err != nil || got != k {
				t.Errorf("%s: parseKey(%q) = %q, %v", s.id, k, got, err)
			}
		}
	}
}

// No two shortcuts share a key, and none has a fixed one.
func TestShortcutsAreApart(t *testing.T) {
	seen := map[string]string{}
	for _, s := range shortcuts {
		for _, k := range s.ownKeys() {
			if seen[k] != "" || fixedKeys[k] != "" {
				t.Errorf("%s has %s, which %s%s", s.id, k, seen[k], fixedKeys[k])
			}
			seen[k] = s.id
		}
	}
}

func TestKeysFromTheConfig(t *testing.T) {
	h := withKeys(t, map[string][]string{"edit": {"F5", "ctrl+e"}, "new": {"c"}, "notes": {}, "settings": {"S"}})
	h.selectTask("Buy milk")
	writes := len(h.srv.Writes)

	h.key("f2") // it has no job now
	if m := h.model(); m.mode != modeNormal {
		t.Errorf("F2 still opens mode %v", m.mode)
	}
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyF5}, {Code: 'e', Mod: tea.ModCtrl}} {
		h.send(k)
		if m := h.model(); m.mode != modeEdit {
			t.Errorf("%s opened mode %v", k, m.mode)
		}
		h.key("esc")
	}
	// c was complete's; notes are turned off.
	h.key("c")
	if m := h.model(); m.mode != modeAdd {
		t.Errorf("c opened mode %v", m.mode)
	}
	h.key("esc", "N")
	if m := h.model(); m.mode != modeNormal || len(h.srv.Writes) != writes {
		t.Errorf("N opened mode %v, %d writes", m.mode, len(h.srv.Writes)-writes)
	}

	// What is on the screen says the keys there are.
	s := h.screen()
	if !strings.Contains(s, "c  new") || strings.Contains(s, "complete") || strings.Contains(s, "  notes") {
		t.Errorf("the bar:\n%s", s)
	}
	h.key("?")
	s = h.screen()
	for _, want := range []string{"F5  or  ctrl+e  edit", "c  new", "gs  or  S  settings", "Q  quit", "shift+↓↑  mark range"} {
		if !strings.Contains(s, want) {
			t.Errorf("? lacks %q:\n%s", want, s)
		}
	}
	for _, gone := range []string{"complete", "  notes", "F2"} {
		if strings.Contains(s, gone) {
			t.Errorf("? still has %q:\n%s", gone, s)
		}
	}
	h.key("?", "S")
	if m := h.model(); m.mode != modeSettings {
		t.Errorf("S opened mode %v", m.mode)
	}
	if s := h.screen(); !strings.Contains(s, "4 changed") {
		t.Errorf("the settings:\n%s", s)
	}
	h.key("S")
	if m := h.model(); m.mode != modeNormal {
		t.Errorf("S didn't close the settings: mode %v", m.mode)
	}
}

func TestWrongKeysInTheConfig(t *testing.T) {
	custom, wrong := readCustom(map[string][]string{
		"edit": {"hold+e"}, "duplicate": {"g"}, "complete": {"X", "esc"}, "today": {"X", "U"}, "frobnicate": {"z"}, "new": {"Q"}, "skip": {"p"}, "quit": {}})
	if want := map[string][]string{"complete": {"X"}, "today": {"U"}}; !reflect.DeepEqual(custom, want) {
		t.Errorf("custom %v, want %v", custom, want)
	}
	all := strings.Join(wrong, "\n")
	for _, want := range []string{"shortcut edit: “hold+e” isn't a key", "shortcut duplicate: g always goes to a list", "shortcut skip: p always sets a priority",
		"shortcut quit: it needs a key", "shortcut new: Q is the key for quit", "shortcut complete: esc always goes back",
		"shortcut today: X is the key for complete", "no shortcut is named “frobnicate”"} {
		if !strings.Contains(all, want) {
			t.Errorf("no word about %q in:\n%s", want, all)
		}
	}
	if len(wrong) != 8 {
		t.Errorf("%d warnings:\n%s", len(wrong), all)
	}
	// The interface says so, and edit keeps its key.
	h := withKeys(t, map[string][]string{"edit": {"hold+e"}})
	if s := h.screen(); !strings.Contains(s, "isn't a key otclip knows") {
		t.Errorf("no warning:\n%s", s)
	}
	h.selectTask("Buy milk")
	h.key("f2")
	if m := h.model(); m.mode != modeEdit {
		t.Errorf("F2 opened mode %v", m.mode)
	}
}

// Quit can have other keys, ctrl+c too. Each asks, and pressed again quits.
func TestQuitCanGetAnotherKey(t *testing.T) {
	ctrl := func(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c, Mod: tea.ModCtrl} }
	h := withKeys(t, map[string][]string{"quit": {"ctrl+q", "ctrl+c"}, "new": {"Q"}})
	if s := h.screen(); !strings.Contains(s, "^Q  or  ^C  quit") || !strings.Contains(s, "Q  new") {
		t.Errorf("the bar:\n%s", s)
	}
	for _, c := range []rune{'q', 'c'} {
		h.send(ctrl(c))
		if s := h.screen(); h.model().mode != modeConfirmQuit || !strings.Contains(s, "enter  or  y  or  ctrl+q  or  ctrl+c  yes") {
			t.Fatalf("ctrl+%c: mode %v\n%s", c, h.model().mode, s)
		}
		if _, cmd := h.m.Update(ctrl(c)); cmd == nil {
			t.Errorf("ctrl+%c twice doesn't quit", c)
		} else if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("ctrl+%c twice doesn't quit", c)
		}
		h.key("Q") // not its key now: no
		if m := h.model(); m.mode != modeNormal {
			t.Errorf("Q left mode %v", m.mode)
		}
	}
	// n is a no, even as the key that asks.
	k := customKeyMap(map[string][]string{"quit": {"n"}})
	if got := k.quitYes(); !slices.Equal(got, []string{"enter", "y"}) {
		t.Errorf("yes is %v", got)
	}
}

// Quit never loses its last key.
func TestQuitKeepsAKey(t *testing.T) {
	h := withKeys(t, nil)
	erase := func() {
		for h.model().input.Value() != "" {
			h.key("backspace")
		}
	}
	h.key(",", "down", "down", "enter", "new task", "enter", "Q")
	if s := h.screen(); h.model().mode != modeShortcutKey || !strings.Contains(s, "Q is the only key for quit") {
		t.Errorf("after Q:\n%s", s)
	}
	h.key("esc")
	erase()
	// With another key, Q is free to go.
	h.key("quit", "+")
	h.send(tea.KeyPressMsg{Code: tea.KeyF10})
	erase()
	h.key("new task", "enter", "Q", "enter")
	if got := h.model().custom; !reflect.DeepEqual(got, map[string][]string{"quit": {"f10"}, "new": {"Q"}}) {
		t.Errorf("custom %v", got)
	}
	// Its own key is another's now, so it can't go back to that alone.
	erase()
	h.key("quit", "ctrl+r")
	if s := h.screen(); !strings.Contains(s, "Q is the key for new task now") || !slices.Equal(h.model().keys.Quit.Keys(), []string{"f10"}) {
		t.Errorf("reset: %v\n%s", h.model().keys.Quit.Keys(), s)
	}
}

func TestChooseKeysInTheSettings(t *testing.T) {
	var saved []string
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{SaveKeys: func(name string, keys []string) error {
		saved = append(saved, fmt.Sprintf("%s=%q", name, keys))
		if keys == nil {
			saved[len(saved)-1] = name + " reset"
		}
		return nil
	}})
	last := func() string {
		out := strings.Join(saved, " ")
		saved = nil
		return out
	}
	h.key(",", "down", "down")
	if s := h.screen(); !strings.Contains(s, "Shortcuts") || !strings.Contains(s, "otclip's own") {
		t.Fatalf("the settings:\n%s", s)
	}
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "complete") || !strings.Contains(s, "more") {
		t.Fatalf("the list:\n%s", s)
	}

	h.key("ed")
	if f := h.model().foundShortcuts(); len(f) < 2 || f[0].id != "edit" {
		t.Fatalf("ed found %v", f)
	}
	h.key("backspace", "backspace")
	// A shortcut is found by its key. A free key is taken at once.
	h.key("F2")
	if f := h.model().foundShortcuts(); len(f) != 1 || f[0].id != "edit" {
		t.Fatalf("F2 found %v", f)
	}
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "press a key…") {
		t.Errorf("no prompt:\n%s", s)
	}
	h.send(tea.KeyPressMsg{Code: tea.KeyF5})
	if s := h.screen(); last() != `edit=["f5"]` || !strings.Contains(s, "edit is now F5") || !strings.Contains(s, "changed") {
		t.Errorf("after F5:\n%s", s)
	}
	// Another key for the same shortcut.
	h.key("+")
	h.send(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if s := h.screen(); last() != `edit=["f5" "ctrl+e"]` || !strings.Contains(s, "edit is now F5 or ctrl+e") {
		t.Errorf("after + ctrl+e:\n%s", s)
	}

	// Fixed keys say why not, and the prompt stays.
	h.key("enter", "g")
	if s := h.screen(); h.model().mode != modeShortcutKey || !strings.Contains(s, "g always goes to a list") {
		t.Errorf("after g:\n%s", s)
	}
	// A key another shortcut has: asks first, and esc leaves both alone.
	h.key("c")
	if s := h.screen(); !strings.Contains(s, "c is the key for “complete”. Use it for “edit” instead?") {
		t.Errorf("after c:\n%s", s)
	}
	h.key("esc")
	if got := last(); got != "" || h.model().mode != modeShortcuts {
		t.Errorf("esc saved %q, mode %v", got, h.model().mode)
	}
	h.key("enter", "c", "enter")
	if s := h.screen(); last() != `edit=["c"]` || !strings.Contains(s, "complete has no key now") {
		t.Errorf("after taking c:\n%s", s)
	}

	// Taking a key the config gave to another shortcut changes both.
	erase := func() {
		for h.model().input.Value() != "" {
			h.key("backspace")
		}
	}
	erase()
	h.key("duplicate", "enter", "c", "enter")
	if got := last(); got != `edit=[] duplicate=["c"]` {
		t.Errorf("saved %s", got)
	}
	erase()
	h.key("edit", "ctrl+r")
	if got := last(); got != "edit reset" || !strings.Contains(h.screen(), "edit has its own keys again") {
		t.Errorf("reset saved %s:\n%s", got, h.screen())
	}
	// complete's key is still taken, then comes back with duplicate's reset.
	erase()
	h.key("complete", "ctrl+r")
	if s := h.screen(); !strings.Contains(s, "complete has its own keys already") || !strings.Contains(s, "no key") {
		t.Errorf("complete:\n%s", s)
	}
	erase()
	h.key("duplicate", "ctrl+r", "esc", "esc")
	if got := last(); got != "duplicate reset" || len(h.model().custom) != 0 || h.model().mode != modeNormal {
		t.Errorf("saved %s, custom %v, mode %v", got, h.model().custom, h.model().mode)
	}
	if !reflect.DeepEqual(h.model().keys, newKeyMap()) {
		t.Error("the keys aren't otclip's own again")
	}
}

// Choosing the keys a shortcut comes with is no change, and a failed save
// says so.
func TestChooseKeysEdges(t *testing.T) {
	fail := false
	var resets []string
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Keys: map[string][]string{"edit": {"f5"}}, SaveKeys: func(name string, keys []string) error {
		if fail {
			return errors.New("disk full")
		}
		if keys == nil {
			resets = append(resets, name)
		}
		return nil
	}})
	h.key(",", "down", "down", "enter", "edit", "enter", "f2")
	if !slices.Equal(resets, []string{"edit"}) || len(h.model().custom) != 0 {
		t.Errorf("resets %v, custom %v", resets, h.model().custom)
	}
	fail = true
	h.key("enter", "J")
	if s := h.screen(); !strings.Contains(s, "couldn't be saved: disk full") {
		t.Errorf("a failed save:\n%s", s)
	}
	for h.model().input.Value() != "" {
		h.key("backspace")
	}
	h.key("zzz")
	if s := h.screen(); !strings.Contains(s, "no shortcut matches") {
		t.Errorf("no match:\n%s", s)
	}
	h.key("enter", "+", "ctrl+r", "down", "up") // nothing to act on
	if m := h.model(); m.mode != modeShortcuts {
		t.Errorf("mode %v", m.mode)
	}
}

// A shortcut's color stays with what it does, not with its key.
func TestColorsFollowTheShortcut(t *testing.T) {
	k := customKeyMap(map[string][]string{"complete": {"X"}, "edit": {"c"}})
	if got := k.capStyle("X").Render("X"); got != capStyle("c").Render("X") {
		t.Errorf("complete is %q", got)
	}
	if got := k.capStyle("c").Render("c"); got != capStyle("F2").Render("c") {
		t.Errorf("edit is %q", got)
	}
	if got := k.capStyle("t").Render("t"); got != keycap("t") {
		t.Errorf("tomorrow is %q", got)
	}
}
