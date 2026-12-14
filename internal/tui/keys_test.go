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
		{"p", modePriority},
		{"Q", modeConfirmQuit},
		{"L", modePickLabel},
		{"@", modePickLabel},
		{"l", modePickLabel},
		{"ctrl+k", modeSearch},
		{"/", modeSearch},
		{"delete", modeConfirmDelete},
		{"backspace", modeConfirmDelete},
		// What these did before has moved to the keys above.
		{"A", modeNormal},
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
		t.Error("a delete that was canceled went ahead")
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

// Q asks before it quits, and ctrl+c never quits; q adds a task, as in
// OpenTodo.
func TestQuit(t *testing.T) {
	letter := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	enter, esc := tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyEscape}
	h := newHarness(t, false)
	// quits presses the keys on a fresh list, and says whether the last quit.
	quits := func(keys ...tea.KeyPressMsg) bool {
		m, quit := h.m, false
		for _, k := range keys {
			if quit {
				t.Fatalf("%v quit too early", keys)
			}
			var cmd tea.Cmd
			m, cmd = m.Update(k)
			if cmd != nil && (k == ctrlC || keys[0] == letter('Q')) {
				_, quit = cmd().(tea.QuitMsg)
			}
		}
		if !quit && keys[0] == letter('Q') && len(keys) > 1 && m.(Model).mode != modeNormal {
			t.Errorf("%v left the question open", keys)
		}
		return quit
	}
	for _, c := range []struct {
		keys []tea.KeyPressMsg
		want bool
	}{
		{[]tea.KeyPressMsg{letter('q')}, false},
		{[]tea.KeyPressMsg{ctrlC}, false},
		{[]tea.KeyPressMsg{letter('Q')}, false},
		{[]tea.KeyPressMsg{letter('Q'), letter('y')}, true},
		{[]tea.KeyPressMsg{letter('Q'), enter}, true},
		{[]tea.KeyPressMsg{letter('Q'), letter('Q')}, true},
		{[]tea.KeyPressMsg{letter('Q'), ctrlC}, false},
		{[]tea.KeyPressMsg{letter('Q'), letter('n')}, false},
		{[]tea.KeyPressMsg{letter('Q'), esc}, false},
		{[]tea.KeyPressMsg{letter('Q'), letter('c')}, false},
	} {
		if got := quits(c.keys...); got != c.want {
			t.Errorf("%v quits: %v, want %v", c.keys, got, c.want)
		}
	}
	if s := h.screen(); !strings.Contains(s, "Q  quit") || !strings.Contains(s, "q  new") {
		t.Errorf("the bar doesn't show the keys:\n%s", s)
	}
	writes := len(h.srv.Writes)
	h.key("Q")
	if s := h.screen(); !strings.Contains(s, "Quit otclip?") || !strings.Contains(s, "enter  or  y  or  Q  yes") || !strings.Contains(s, "n  or  esc  no") {
		t.Errorf("no question:\n%s", s)
	}
	// Any key but yes stays, and does nothing else.
	h.key("c")
	if m := h.model(); m.mode != modeNormal || len(h.srv.Writes) != writes {
		t.Errorf("Q c: mode %v, %d writes", m.mode, len(h.srv.Writes)-writes)
	}
}

// p waits for a number, so p1 sets a priority here as it does in quick-add.
func TestPriorityKeys(t *testing.T) {
	h := newHarness(t, false)
	prio := func(title string) any { return h.serverTask(title)["priority"] }
	h.selectTask("Buy milk")
	h.key("p")
	if s := h.screen(); !strings.Contains(s, "Priority of “Buy milk”") || !strings.Contains(s, "1  p1") || !strings.Contains(s, "4  p4") {
		t.Errorf("no prompt after p:\n%s", s)
	}
	h.key("1")
	if p := prio("Buy milk"); p != float64(1) || h.model().mode != modeNormal {
		t.Errorf("p 1 set priority %v, mode %v", p, h.model().mode)
	}
	h.key("3")
	if p := prio("Buy milk"); p != float64(3) {
		t.Errorf("3 set priority %v", p)
	}
	// Another key, or esc, changes nothing: p c must not complete the task.
	writes := len(h.srv.Writes)
	h.key("p", "c", "p", "5", "p", "esc")
	if len(h.srv.Writes) != writes || h.model().mode != modeNormal {
		t.Errorf("%d writes, mode %v", len(h.srv.Writes)-writes, h.model().mode)
	}
	// Marked tasks all get it, as one undo.
	h.key("x")
	h.selectTask("Pay rent")
	h.key("x", "p", "2")
	if a, b := prio("Buy milk"), prio("Pay rent"); a != float64(2) || b != float64(2) {
		t.Errorf("marked tasks have priorities %v and %v", a, b)
	}
	h.key("ctrl+z")
	if p := prio("Buy milk"); p != float64(3) {
		t.Errorf("after undo: %v", p)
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
	h.key("gz", "g", "esc")
	if m := h.model(); m.mode != modeNormal || m.view != viewToday || m.viewOn || len(h.srv.Writes) != writes {
		t.Errorf("g z or g esc did something: mode %v, view %v, %d writes", m.mode, m.view, len(h.srv.Writes)-writes)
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

// A shortcut with two keys shows both, as "this or that", in the bar and in
// the ? list.
func TestBothKeysAreShown(t *testing.T) {
	h := newHarness(t, false)
	h.send(tea.WindowSizeMsg{Width: 300, Height: 40})
	for _, want := range []string{"L  or  @  labels…", "m  or  #  project…", "/  or  ^K  search", "tab  or  `  Upcoming"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("the bar lacks %q:\n%s", want, s)
		}
	}
	h.key("?")
	for _, want := range []string{"L  or  @  labels…", "m  or  #  project…", "s  schedule…", "Y  or  ~  energy…", "/  or  ctrl+k  search", "ctrl+z  undo",
		"del  or  backspace  delete", "gg  or  home  top", "h  or  ←  back", "tab  or  `  Upcoming", "1-4  or  p1-4  priority", "shift+↓↑  mark range",
		"Q  quit", "gi  Inbox", "gv  saved views", "gs  or  ,  settings", "V  compact view", "enter  details"} {
		if s := h.screen(); !strings.Contains(s, want) {
			t.Errorf("? lacks %q:\n%s", want, s)
		}
	}
}

// The ? list fits on a screen of an ordinary size, down to its last key.
func TestHelpFits(t *testing.T) {
	for _, size := range []struct{ w, h int }{{100, 30}, {110, 34}, {120, 34}, {200, 50}} {
		h := newHarness(t, false)
		h.send(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		h.key("?")
		s := h.screen()
		if n := strings.Count(s, "\n") + 1; n > size.h {
			t.Errorf("%dx%d: the screen is %d lines tall", size.w, size.h, n)
		}
		for _, want := range []string{"Task", "Edit", "Move around", "View", "Q  quit", "saved views"} {
			if !strings.Contains(s, want) {
				t.Errorf("%dx%d: ? lacks %q:\n%s", size.w, size.h, want, s)
			}
		}
	}
}
