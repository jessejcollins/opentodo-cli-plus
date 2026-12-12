package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The keys otclip shares with OpenTodo's web app open what they do there.
func TestOpenTodoKeys(t *testing.T) {
	h := newHarness(t, false)
	for _, c := range []struct {
		key  string
		want mode
	}{
		{"q", modeAdd},
		{"a", modeAddSubtask},
		{"m", modePickProject},
		{"#", modePickProject},
		{"s", modeMove},
		{"~", modePickEnergy},
		{"Y", modePickEnergy},
		{"gv", modePickView},
		{"gs", modeSettings},
		{"g", modeGo},
		{"L", modePickLabel},
		{"@", modePickLabel},
		{"l", modePickLabel},
		{"ctrl+k", modeSearch},
		{"/", modeSearch},
		{"delete", modeConfirmDelete},
		{"backspace", modeConfirmDelete},
		// What these did before has moved to the keys above.
		{"A", modeNormal},
		{"D", modeNormal},
		{"n", modeNormal},
		{"p", modeNormal},
		{"x", modeNormal},
		{"u", modeNormal},
		{"v", modeNormal},
		{"space", modeNormal},
	} {
		h.selectTask("Buy milk")
		h.key(c.key)
		if got := h.model().mode; got != c.want {
			t.Errorf("%s opened mode %v, want %v", c.key, got, c.want)
		}
		h.key("esc")
	}
	if h.serverTask("Buy milk")["deleted_at"] != nil {
		t.Error("a delete that was cancelled went ahead")
	}
	if h.serverTask("Buy milk")["completed_at"] != nil {
		t.Error("x completed a task")
	}
}

// Undo is ctrl+z alone, as in OpenTodo, and space and v do nothing: OpenTodo
// gives them other jobs.
func TestFreedKeys(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Buy milk")
	h.key("1")
	if p := h.serverTask("Buy milk")["priority"]; p != float64(1) {
		t.Fatalf("1 set priority %v", p)
	}
	h.key("u", "space", "v")
	if p := h.serverTask("Buy milk")["priority"]; p != float64(1) {
		t.Errorf("u undid the priority (%v)", p)
	}
	if m := h.model(); m.details || m.compact {
		t.Errorf("space or v changed the view: details %v, compact %v", m.details, m.compact)
	}
	h.key("ctrl+z")
	if p := h.serverTask("Buy milk")["priority"]; p == float64(1) {
		t.Error("ctrl+z didn't undo the priority")
	}
	h.key("V")
	if !h.model().compact {
		t.Error("V didn't make the list compact")
	}
}

// q adds a task, as in OpenTodo, so only ctrl+c quits.
func TestOnlyCtrlCQuits(t *testing.T) {
	quits := func(msg tea.KeyPressMsg) bool {
		h := newHarness(t, false)
		_, cmd := h.m.Update(msg)
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	if quits(tea.KeyPressMsg{Code: 'q', Text: "q"}) {
		t.Error("q quits")
	}
	if !quits(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}) {
		t.Error("ctrl+c doesn't quit")
	}
	h := newHarness(t, false)
	if s := h.screen(); !strings.Contains(s, "^C  quit") || !strings.Contains(s, "q  new") {
		t.Errorf("the bar doesn't show the keys:\n%s", s)
	}
}

// g waits for a second key: a list, or g again for the top.
func TestGoKeys(t *testing.T) {
	h := newHarness(t, false)
	for _, c := range []struct {
		keys string
		want viewKind
	}{{"gi", viewInbox}, {"gu", viewUpcoming}, {"gu", viewUpcoming}, {"gt", viewToday}} {
		h.key(c.keys)
		if m := h.model(); m.view != c.want || m.mode != modeNormal {
			t.Errorf("%s shows %v in mode %v, want %v", c.keys, m.view, m.mode, c.want)
		}
	}

	first := h.selectedTitle()
	h.key("jj")
	if h.selectedTitle() == first {
		t.Fatal("j didn't move")
	}
	h.key("g")
	if s := h.screen(); !strings.Contains(s, "Go to…") || !strings.Contains(s, "u  Upcoming") {
		t.Errorf("no go-to prompt:\n%s", s)
	}
	h.key("g")
	if got := h.selectedTitle(); got != first {
		t.Errorf("g g selected %q, want %q", got, first)
	}

	// A key that goes nowhere doesn't act on the task, and esc cancels.
	writes := len(h.srv.Writes)
	h.key("gc", "g", "esc")
	if m := h.model(); m.mode != modeNormal || m.view != viewToday || len(h.srv.Writes) != writes {
		t.Errorf("g c or g esc did something: mode %v, view %v, %d writes", m.mode, m.view, len(h.srv.Writes)-writes)
	}

	// It leaves the search, a saved view and the subtask view.
	h.key("/", "trip", "enter", "gi")
	if m := h.model(); m.searchOn || m.view != viewInbox {
		t.Errorf("g i left the search open (%v) or shows %v", m.searchOn, m.view)
	}
	h.key("gu")
	h.selectTask("Plan the trip")
	h.key("right", "gt")
	if m := h.model(); len(m.sub) != 0 || m.view != viewToday {
		t.Errorf("g t left the subtasks open (%d) or shows %v", len(m.sub), m.view)
	}
}

// A shortcut with two keys shows both, in the bar and in the ? list.
func TestBothKeysAreShown(t *testing.T) {
	h := newHarness(t, false)
	h.send(tea.WindowSizeMsg{Width: 300, Height: 40})
	for _, want := range []string{"L @  labels…", "m #  project…", "/ ^K  search"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("the bar lacks %q:\n%s", want, s)
		}
	}
	h.key("?")
	for _, want := range []string{"L @  labels…", "m #  project…", "s  schedule…", "Y ~  energy…", "/ ctrl+k  search", "ctrl+z  undo",
		"del backspace  delete", "gg home  top", "gi  Inbox", "gv  saved views", "gs ,  settings", "V  compact view", "enter  details"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("? lacks %q:\n%s", want, s)
		}
	}
}

// The ? list fits on a screen of an ordinary size, down to its last key.
func TestHelpFits(t *testing.T) {
	for _, size := range []struct{ w, h int }{{100, 30}, {110, 34}, {200, 50}} {
		h := newHarness(t, false)
		h.send(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		h.key("?")
		s := h.screen()
		if n := strings.Count(s, "\n") + 1; n > size.h {
			t.Errorf("%dx%d: the screen is %d lines tall", size.w, size.h, n)
		}
		for _, want := range []string{"Task", "Edit", "Move around", "View", "quit"} {
			if !strings.Contains(s, want) {
				t.Errorf("%dx%d: ? lacks %q:\n%s", size.w, size.h, want, s)
			}
		}
	}
}
