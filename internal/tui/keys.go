package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
)

type keyMap struct {
	Up, Down, Top, Bottom, PageUp, PageDown key.Binding
	NextView, PrevView                      key.Binding
	Subtasks, Back                          key.Binding

	Complete, Tomorrow, Today, Skip, MoveTo key.Binding
	Project, Labels, Focus, Evening         key.Binding
	New, AddSubtask, Edit, Priority, Delete key.Binding
	Notes, Energy, Estimate, Deadline       key.Binding
	// AddHere is A in the subtask view, where it adds to the task shown; it
	// is only for the shortcut bar.
	AddHere                               key.Binding
	Undo                                  key.Binding
	Details, Compact, Refresh, Help, Quit key.Binding
	Search, CloseSearch                   key.Binding
	Views, CloseView                      key.Binding
	Settings                              key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k ↑", "up")),
		Down:     key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j ↓", "down")),
		Top:      key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top")),
		Bottom:   key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
		PageUp:   key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("ctrl+u", "page up")),
		PageDown: key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("ctrl+d", "page down")),
		NextView: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next view")),
		PrevView: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous view")),
		Subtasks: key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "subtasks")),
		Back:     key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←", "back")),

		Complete: key.NewBinding(key.WithKeys("c", "x"), key.WithHelp("c", "complete")),
		Tomorrow: key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tomorrow")),
		Today:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "today")),
		Skip:     key.NewBinding(key.WithKeys("s", "K"), key.WithHelp("s", "skip")),
		MoveTo:   key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move do on…")),
		Project:  key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "project…")),
		Labels:   key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "labels…")),
		Focus:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "focus")),
		Evening:  key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "evening")),
		New:      key.NewBinding(key.WithKeys("n", "a"), key.WithHelp("n", "new")),
		// Like n, but under the selected task.
		AddSubtask: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "add subtask")),
		AddHere:    key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "add subtask")),
		Edit:       key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "edit")),
		Notes:      key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "notes")),
		Energy:     key.NewBinding(key.WithKeys("Y"), key.WithHelp("Y", "energy…")),
		Estimate:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "estimate…")),
		Deadline:   key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "deadline…")),
		Priority:   key.NewBinding(key.WithKeys("1", "2", "3", "4"), key.WithHelp("1-4", "priority")),
		Delete:     key.NewBinding(key.WithKeys("D", "delete"), key.WithHelp("D", "delete")),
		Undo:       key.NewBinding(key.WithKeys("u", "ctrl+z"), key.WithHelp("u", "undo")),

		Details: key.NewBinding(key.WithKeys("enter", "space"), key.WithHelp("enter", "details")),
		Compact: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "compact view")),
		Refresh: key.NewBinding(key.WithKeys("r", "ctrl+r"), key.WithHelp("r", "refresh")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "all keys")),
		Search:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		// esc is handled in updateNormal; this binding only labels it.
		CloseSearch: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close search")),
		Views:       key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "saved views")),
		CloseView:   key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close view")),
		Settings:    key.NewBinding(key.WithKeys(","), key.WithHelp(",", "settings")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// activeKeys is the key map with the bindings that do nothing for the current
// selection turned off, so the shortcut bar only offers what applies: no
// skip for a task that doesn't repeat, no "today" for a task already due today.
func (m Model) activeKeys() keyMap {
	k := m.keys
	t, ok := m.selected()
	for _, b := range []*key.Binding{&k.Complete, &k.Tomorrow, &k.Today, &k.Skip, &k.MoveTo, &k.Project, &k.Labels, &k.Focus, &k.Evening,
		&k.AddSubtask, &k.Edit, &k.Notes, &k.Energy, &k.Estimate, &k.Deadline, &k.Priority, &k.Delete, &k.Details} {
		b.SetEnabled(ok)
	}
	if ok {
		due := ""
		if t.Due != nil {
			due = t.Due.Date
		}
		now := m.today()
		k.Today.SetEnabled(due != now.Format(time.DateOnly))
		k.Tomorrow.SetEnabled(due != now.AddDate(0, 0, 1).Format(time.DateOnly))
		_, _, recurring := t.OccurrenceKey()
		k.Skip.SetEnabled(recurring)
		if m.focusSet[t.ID] {
			k.Focus.SetHelp("f", "unfocus")
		}
		if t.Evening {
			k.Evening.SetHelp("E", "not evening")
		}
	}
	inSub := len(m.sub) > 0
	k.Subtasks.SetEnabled(ok && m.progress[t.ID].Total > 0)
	k.Back.SetEnabled(inSub)
	k.AddHere.SetEnabled(inSub)
	if inSub {
		// n and p belong to top-level tasks; A adds to the task shown.
		k.New.SetEnabled(false)
		k.Project.SetEnabled(false)
		k.AddSubtask.SetEnabled(true)
	}
	// A completed task, in the subtask view or a saved view that lists them.
	if ok && t.CompletedAt != nil {
		k.Complete.SetHelp("c", "reopen")
		for _, b := range []*key.Binding{&k.Tomorrow, &k.Today, &k.Skip, &k.MoveTo, &k.Focus, &k.Evening} {
			b.SetEnabled(false)
		}
	}
	k.Undo.SetEnabled(len(m.undo) > 0)
	k.CloseSearch.SetEnabled(m.searchOn)
	k.CloseView.SetEnabled(m.viewOn && !inSub)
	next := (m.view + 1) % numViews
	k.NextView.SetHelp("tab", next.String())
	if m.compact {
		k.Compact.SetHelp("v", "roomy view")
	}
	return k
}

// shortHelp is the bottom bar, most useful first.
func (k keyMap) shortHelp() []key.Binding {
	return []key.Binding{k.CloseSearch, k.CloseView, k.Back, k.Complete, k.Tomorrow, k.Today, k.Skip, k.Subtasks, k.AddHere, k.New, k.Undo, k.Focus, k.Evening, k.Search, k.Views, k.NextView, k.MoveTo, k.Project, k.Labels, k.Notes, k.Estimate, k.Energy, k.Deadline}
}

type helpSection struct {
	title    string
	bindings []key.Binding
}

// fullHelp is the ? overlay.
func (k keyMap) fullHelp() []helpSection {
	return []helpSection{
		{"Task", []key.Binding{k.Complete, k.Tomorrow, k.Today, k.Skip, k.Focus, k.Evening, k.MoveTo, k.Project, k.Labels}},
		{"Edit", []key.Binding{k.New, k.AddSubtask, k.Edit, k.Notes, k.Estimate, k.Deadline, k.Priority, k.Energy, k.Delete, k.Undo}},
		{"Move around", []key.Binding{k.Down, k.Up, k.Top, k.Bottom, k.PageDown, k.PageUp, k.Subtasks, k.Back}},
		{"View", []key.Binding{k.NextView, k.Search, k.Views, k.Details, k.Compact, k.Refresh, k.Settings, k.Help, k.Quit}},
	}
}
