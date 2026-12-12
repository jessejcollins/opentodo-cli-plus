package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
)

type keyMap struct {
	Up, Down, Top, Bottom, PageUp, PageDown key.Binding
	NextView, PrevView                      key.Binding
	Subtasks, Back                          key.Binding
	// Go is g, which waits for a second key (see updateGo). The others
	// only label what can follow it.
	Go, GoInbox, GoToday, GoUpcoming, GoViews, GoSettings            key.Binding
	GoAnytime, GoSomeday, GoCompleted, GoLabels, GoProjects, GoTrash key.Binding
	// Restore is r in the Trash.
	Restore key.Binding

	Complete, Tomorrow, Today, Skip, MoveTo key.Binding
	Project, Labels, Focus, Evening         key.Binding
	New, AddSubtask, Edit, Priority, Delete key.Binding
	Duplicate, Someday                      key.Binding
	Notes, Energy, Estimate, Deadline       key.Binding
	// AddHere is a in the subtask view, where it adds to the task shown; it
	// is only for the shortcut bar.
	AddHere                               key.Binding
	Undo                                  key.Binding
	Details, Compact, Refresh, Help, Quit key.Binding
	Search, CloseSearch                   key.Binding
	CloseView                             key.Binding
	Settings                              key.Binding
}

// newKeyMap sets each shortcut's keys. One with several shows them all, side
// by side on one keycap ("L @").
func newKeyMap() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k ↑", "up")),
		Down:     key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j ↓", "down")),
		Top:      key.NewBinding(key.WithKeys("home"), key.WithHelp("gg home", "top")),
		Bottom:   key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G end", "bottom")),
		PageUp:   key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("ctrl+u pgup", "page up")),
		PageDown: key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("ctrl+d pgdn", "page down")),
		NextView: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next view")),
		PrevView: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous view")),
		Subtasks: key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "subtasks")),
		Back:     key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("← h", "back")),

		Go:          key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "go to…")),
		GoInbox:     key.NewBinding(key.WithKeys("i"), key.WithHelp("gi", "Inbox")),
		GoToday:     key.NewBinding(key.WithKeys("t"), key.WithHelp("gt", "Today")),
		GoUpcoming:  key.NewBinding(key.WithKeys("u"), key.WithHelp("gu", "Upcoming")),
		GoAnytime:   key.NewBinding(key.WithKeys("n"), key.WithHelp("gn", "Anytime")),
		GoSomeday:   key.NewBinding(key.WithKeys("o"), key.WithHelp("go", "Someday")),
		GoCompleted: key.NewBinding(key.WithKeys("c"), key.WithHelp("gc", "Completed")),
		GoLabels:    key.NewBinding(key.WithKeys("l"), key.WithHelp("gl", "a label…")),
		GoProjects:  key.NewBinding(key.WithKeys("P"), key.WithHelp("gP", "a project…")),
		GoTrash:     key.NewBinding(key.WithKeys("x"), key.WithHelp("gx", "Trash")),
		GoViews:     key.NewBinding(key.WithKeys("v"), key.WithHelp("gv", "saved views")),
		Restore:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restore")),
		GoSettings:  key.NewBinding(key.WithKeys("s"), key.WithHelp("gs ,", "settings")),

		Complete: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "complete")),
		Tomorrow: key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tomorrow")),
		Today:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "today")),
		Skip:     key.NewBinding(key.WithKeys("K"), key.WithHelp("K", "skip")),
		MoveTo:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "schedule…")),
		Project:  key.NewBinding(key.WithKeys("m", "#"), key.WithHelp("m #", "project…")),
		Labels:   key.NewBinding(key.WithKeys("L", "@", "l"), key.WithHelp("L @", "labels…")),
		Focus:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "focus")),
		Evening:  key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "evening")),
		New:      key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "new")),
		// Like q, but under the selected task.
		AddSubtask: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add subtask")),
		AddHere:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add subtask")),
		Edit:       key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "edit")),
		Notes:      key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "notes")),
		Energy:     key.NewBinding(key.WithKeys("Y", "~"), key.WithHelp("Y ~", "energy…")),
		Estimate:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "estimate…")),
		Deadline:   key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "deadline…")),
		Priority:   key.NewBinding(key.WithKeys("1", "2", "3", "4"), key.WithHelp("1-4", "priority")),
		// Backspace too: it is the key a Mac labels "delete".
		Delete: key.NewBinding(key.WithKeys("delete", "backspace"), key.WithHelp("del backspace", "delete")),
		Undo:   key.NewBinding(key.WithKeys("ctrl+z"), key.WithHelp("ctrl+z", "undo")),
		// Copies the task and its open subtasks, as Shift+D does in OpenTodo.
		Duplicate: key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "duplicate")),
		Someday:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "someday")),

		// Space is kept free, for ticking tasks as OpenTodo does.
		Details: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details")),
		Compact: key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "compact view")),
		Refresh: key.NewBinding(key.WithKeys("r", "ctrl+r"), key.WithHelp("r ctrl+r", "refresh")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "all keys")),
		Search:  key.NewBinding(key.WithKeys("/", "ctrl+k"), key.WithHelp("/ ctrl+k", "search")),
		// esc is handled in updateNormal; this binding only labels it.
		CloseSearch: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close search")),
		CloseView:   key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close view")),
		// , as well as g s; GoSettings shows both.
		Settings: key.NewBinding(key.WithKeys(","), key.WithHelp(",", "settings")),
		Quit:     key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
	}
}

// activeKeys is the key map with the bindings that do nothing for the current
// selection turned off, so the shortcut bar only offers what applies: no
// skip for a task that doesn't repeat, no "today" for a task already due today.
func (m Model) activeKeys() keyMap {
	k := m.keys
	t, ok := m.selected()
	for _, b := range []*key.Binding{&k.Complete, &k.Tomorrow, &k.Today, &k.Skip, &k.MoveTo, &k.Project, &k.Labels, &k.Focus, &k.Evening,
		&k.AddSubtask, &k.Edit, &k.Notes, &k.Energy, &k.Estimate, &k.Deadline, &k.Priority, &k.Delete, &k.Details,
		&k.Duplicate, &k.Someday} {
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
		if isSomeday(t) {
			k.Someday.SetHelp("n", "not someday")
		}
	}
	inSub := len(m.sub) > 0
	k.Subtasks.SetEnabled(ok && m.progress[t.ID].Total > 0)
	k.Back.SetEnabled(inSub)
	k.AddHere.SetEnabled(inSub)
	if inSub {
		// q and # belong to top-level tasks; a adds to the task shown.
		k.New.SetEnabled(false)
		k.Project.SetEnabled(false)
		k.AddSubtask.SetEnabled(true)
	}
	// A completed task, in the subtask view or a saved view that lists them.
	if ok && t.CompletedAt != nil {
		k.Complete.SetHelp("c", "reopen")
		for _, b := range []*key.Binding{&k.Tomorrow, &k.Today, &k.Skip, &k.MoveTo, &k.Focus, &k.Evening, &k.Someday} {
			b.SetEnabled(false)
		}
	}
	k.Restore.SetEnabled(ok && m.inTrash())
	if m.inTrash() {
		k.Refresh.SetHelp("ctrl+r", "refresh") // r restores here
	}
	if ok && t.DeletedAt != nil {
		// In the Trash, only restoring and the details apply.
		for _, b := range []*key.Binding{&k.Complete, &k.Tomorrow, &k.Today, &k.Skip, &k.MoveTo, &k.Project, &k.Labels, &k.Focus,
			&k.Evening, &k.AddSubtask, &k.Edit, &k.Notes, &k.Energy, &k.Estimate, &k.Deadline, &k.Priority, &k.Delete,
			&k.Duplicate, &k.Someday, &k.Subtasks} {
			b.SetEnabled(false)
		}
	}
	k.Undo.SetEnabled(len(m.undo) > 0)
	k.CloseSearch.SetEnabled(m.searchOn)
	k.CloseView.SetEnabled(m.viewOn && !inSub)
	next := (m.view + 1) % numViews
	k.NextView.SetHelp("tab", next.String())
	if m.compact {
		k.Compact.SetHelp("V", "roomy view")
	}
	return k
}

// shortHelp is the bottom bar, most useful first.
func (k keyMap) shortHelp() []key.Binding {
	return []key.Binding{k.CloseSearch, k.CloseView, k.Back, k.Restore, k.Complete, k.AddHere, k.Tomorrow, k.Today, k.Skip, k.Subtasks, k.New, k.Undo, k.Focus, k.Evening, k.Search, k.GoViews, k.NextView, k.MoveTo, k.Project, k.Labels, k.Notes, k.Estimate, k.Energy, k.Deadline}
}

type helpSection struct {
	title    string
	bindings []key.Binding
}

// goPlaces is the lists g goes to, in the order the ? list and g's prompt
// name them. (g s, for the settings, is in the ? list's View column.)
func (k keyMap) goPlaces() []key.Binding {
	return []key.Binding{k.GoInbox, k.GoToday, k.GoUpcoming, k.GoAnytime, k.GoSomeday, k.GoCompleted, k.GoTrash,
		k.GoLabels, k.GoProjects, k.GoViews}
}

// fullHelp is the ? overlay; goPlaces follow it.
func (k keyMap) fullHelp() []helpSection {
	return []helpSection{
		{"Task", []key.Binding{k.Complete, k.Tomorrow, k.Today, k.Skip, k.Focus, k.Evening, k.Someday, k.MoveTo, k.Project, k.Labels}},
		{"Edit", []key.Binding{k.New, k.AddSubtask, k.Edit, k.Notes, k.Estimate, k.Deadline, k.Priority, k.Energy, k.Duplicate, k.Delete, k.Undo}},
		{"Move around", []key.Binding{k.Down, k.Up, k.Top, k.Bottom, k.PageDown, k.PageUp, k.Subtasks, k.Back}},
		{"View", []key.Binding{k.NextView, k.Go, k.Search, k.Details, k.Compact, k.Refresh, k.GoSettings, k.Help, k.Quit}},
	}
}
