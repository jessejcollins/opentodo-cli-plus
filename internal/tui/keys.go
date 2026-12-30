package tui

import (
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

type keyMap struct {
	Up, Down, Top, Bottom, PageUp, PageDown key.Binding
	NextView, PrevView                      key.Binding
	Subtasks, Back                          key.Binding
	// Go is g, which waits for a second key (see updateGo). The others
	// only label what can follow it.
	Go, GoInbox, GoToday, GoUpcoming, GoViews, GoSettings            key.Binding
	GoAnytime, GoSomeday, GoCompleted, GoLabels, GoProjects, GoTrash key.Binding
	GoBuiltIn, GoTimer                                               key.Binding
	// Restore is r in the Trash.
	Restore key.Binding

	Complete, Tomorrow, Today, Skip, MoveTo key.Binding
	StopRepeat, ReopenSubtasks              key.Binding
	Project, Labels, Focus, Evening         key.Binding
	New, AddSubtask, Edit, Priority, Delete key.Binding
	// SetPriority is p, which waits for a number (see updatePriority), so p1
	// sets a priority as it does in quick-add. Priority shows both ways.
	SetPriority                       key.Binding
	Duplicate, Someday                key.Binding
	Notes, Energy, Estimate, Deadline key.Binding
	// AddHere is a in the subtask view, where it adds to the task shown; it
	// is only for the shortcut bar.
	AddHere    key.Binding
	Undo, Redo key.Binding
	// Mark and the others choose the tasks to act on; Unmark only labels esc.
	Mark, MarkDown, MarkUp, MarkAll, Unmark key.Binding
	Details, Compact, Refresh, Help         key.Binding
	Quit                                    key.Binding
	Search, CloseSearch                     key.Binding
	CloseView                               key.Binding
	Settings                                key.Binding
	// Ask is I, as for OpenTodo's own assistant (see ask.go).
	Ask key.Binding
	// Timer is F, which starts a focus session on a task; g F goes to the
	// one that runs, as in OpenTodo (see timer.go).
	Timer key.Binding

	// With other keys chosen (see customKeyMap): the key whose color the
	// first key of a changed shortcut has, and whether marking a range up
	// and down have a line each in the ? list.
	colors     map[string]string
	marksApart bool
}

// newKeyMap sets each shortcut's keys. The help of one with several names them
// with a space between, the main one first: each is drawn as its own keycap,
// "L or @" (see keycaps).
func newKeyMap() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k ↑", "up")),
		Down:     key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j ↓", "down")),
		Top:      key.NewBinding(key.WithKeys("home"), key.WithHelp("gg home", "top")),
		Bottom:   key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G end", "bottom")),
		PageUp:   key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("ctrl+u pgup", "page up")),
		PageDown: key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("ctrl+d pgdn", "page down")),
		NextView: key.NewBinding(key.WithKeys("tab", "`"), key.WithHelp("tab `", "next view")),
		PrevView: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous view")),
		Subtasks: key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "subtasks")),
		Back:     key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("h ←", "back")),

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
		GoBuiltIn:   key.NewBinding(key.WithKeys("V"), key.WithHelp("gV", "built-in views")),
		GoTimer:     key.NewBinding(key.WithKeys("F"), key.WithHelp("gF", "Focus timer")),
		Restore:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restore")),
		GoSettings:  key.NewBinding(key.WithKeys("s"), key.WithHelp("gs ,", "settings")),

		Complete: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "complete")),
		Tomorrow: key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tomorrow")),
		Today:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "today")),
		Skip:     key.NewBinding(key.WithKeys("K"), key.WithHelp("K", "skip")),
		// Free in OpenTodo, where the repeat is cleared in the task's panel.
		StopRepeat: key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "stop repeating")),
		// Free in OpenTodo, which has a checkbox under the repeat rule.
		ReopenSubtasks: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "reopen subtasks")),
		MoveTo:         key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "schedule…")),
		Project:        key.NewBinding(key.WithKeys("m", "#"), key.WithHelp("m #", "project…")),
		Labels:         key.NewBinding(key.WithKeys("L", "@", "l"), key.WithHelp("L @", "labels…")),
		Focus:          key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "focus")),
		Evening:        key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "evening")),
		New:            key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "new")),
		// Like q, but under the selected task.
		AddSubtask:  key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add subtask")),
		AddHere:     key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add subtask")),
		Edit:        key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "edit")),
		Notes:       key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "notes")),
		Energy:      key.NewBinding(key.WithKeys("Y", "~"), key.WithHelp("Y ~", "energy…")),
		Estimate:    key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "estimate…")),
		Deadline:    key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "deadline…")),
		Priority:    key.NewBinding(key.WithKeys("1", "2", "3", "4"), key.WithHelp("1-4 p1-4", "priority")),
		SetPriority: key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "priority…")),
		// Backspace too: it is the key a Mac labels "delete".
		Delete: key.NewBinding(key.WithKeys("delete", "backspace"), key.WithHelp("del backspace", "delete")),
		Undo:   key.NewBinding(key.WithKeys("ctrl+z"), key.WithHelp("ctrl+z", "undo")),
		Redo:   key.NewBinding(key.WithKeys("ctrl+y"), key.WithHelp("ctrl+y", "redo")),

		// As OpenTodo ticks tasks: x or space, then a range or the list.
		Mark:     key.NewBinding(key.WithKeys("x", "space"), key.WithHelp("x space", "mark")),
		MarkDown: key.NewBinding(key.WithKeys("shift+down"), key.WithHelp("shift+↓↑", "mark range")),
		MarkUp:   key.NewBinding(key.WithKeys("shift+up"), key.WithHelp("shift+↑", "mark up")),
		MarkAll:  key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "mark all")),
		// esc is handled in updateNormal; this binding only labels it.
		Unmark: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "unmark")),

		// Copies the task and its open subtasks, as Shift+D does in OpenTodo.
		Duplicate: key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "duplicate")),
		Someday:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "someday")),

		Details: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details")),
		Compact: key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "compact view")),
		Refresh: key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "refresh")),
		Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "all keys")),
		Search:  key.NewBinding(key.WithKeys("/", "ctrl+k"), key.WithHelp("/ ctrl+k", "search")),
		// esc is handled in updateNormal; this binding only labels it.
		CloseSearch: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close search")),
		CloseView:   key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close view")),
		// , as well as g s; GoSettings shows both.
		Settings: key.NewBinding(key.WithKeys(","), key.WithHelp(",", "settings")),
		Ask:      key.NewBinding(key.WithKeys("I"), key.WithHelp("I", "ask Claude…")),
		Timer:    key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "focus timer")),
		// Q asks first. ctrl+c doesn't quit: it is too easy to press by habit.
		Quit: key.NewBinding(key.WithKeys("Q"), key.WithHelp("Q", "quit")),
	}
}

// describe changes what b is said to do, and not its keys.
func describe(b *key.Binding, desc string) { b.SetHelp(b.Help().Key, desc) }

// capStyle is the color of a shortcut with these keys: that of the first key
// it has when none is changed.
func (k keyMap) capStyle(keys string) lipgloss.Style {
	first := firstKey(keys)
	if own, ok := k.colors[first]; ok {
		first = own
	}
	return capStyle(first)
}

// quitYes are the keys that answer yes to "Quit otclip?": enter, y and the
// ones that ask. n stays a no.
func (k keyMap) quitYes() []string {
	yes := []string{"enter", "y"}
	for _, q := range k.Quit.Keys() {
		if q != "n" && !slices.Contains(yes, q) {
			yes = append(yes, q)
		}
	}
	return yes
}

// activeKeys is the key map with the bindings that do nothing for the current
// selection turned off, so the shortcut bar only offers what applies: no
// skip for a task that doesn't repeat, no "today" for a task already due today.
func (m Model) activeKeys() keyMap {
	k := m.keys
	t, ok := m.selected()
	for _, b := range []*key.Binding{&k.Complete, &k.Tomorrow, &k.Today, &k.Skip, &k.StopRepeat, &k.ReopenSubtasks, &k.MoveTo, &k.Project, &k.Labels, &k.Focus, &k.Evening,
		&k.AddSubtask, &k.Edit, &k.Notes, &k.Energy, &k.Estimate, &k.Deadline, &k.Priority, &k.SetPriority, &k.Delete, &k.Details,
		&k.Duplicate, &k.Someday, &k.Timer} {
		b.SetEnabled(ok)
	}
	if ok {
		due := ""
		if t.Due != nil {
			due = t.Due.Date
		}
		now := m.today()
		today, tomorrow := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
		// Not where a repeat brings it anyway (repeats.go).
		k.Today.SetEnabled(due != today && m.repeatRefusal(t, today) == "")
		k.Tomorrow.SetEnabled(due != tomorrow && m.repeatRefusal(t, tomorrow) == "")
		_, _, recurring := t.OccurrenceKey()
		k.Skip.SetEnabled(recurring)
		k.StopRepeat.SetEnabled(t.IsSeries())
		k.ReopenSubtasks.SetEnabled(canReopenSubtasks(t) && (t.ReopenSubtasks || m.progress[t.ID].Total > 0))
		if reopensSubtasks(t) {
			describe(&k.ReopenSubtasks, "don't reopen")
		}
		if m.focusSet[t.ID] {
			describe(&k.Focus, "unfocus")
		}
		if t.Evening {
			describe(&k.Evening, "not evening")
		}
		if isSomeday(t) {
			describe(&k.Someday, "not someday")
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
		describe(&k.Complete, "reopen")
		for _, b := range []*key.Binding{&k.Tomorrow, &k.Today, &k.Skip, &k.StopRepeat, &k.ReopenSubtasks, &k.MoveTo, &k.Focus, &k.Evening, &k.Someday, &k.Timer} {
			b.SetEnabled(false)
		}
	}
	k.Restore.SetEnabled(ok && m.inTrash())
	if ok && t.DeletedAt != nil {
		// In the Trash, only restoring and the details apply.
		for _, b := range []*key.Binding{&k.Complete, &k.Tomorrow, &k.Today, &k.Skip, &k.StopRepeat, &k.ReopenSubtasks, &k.MoveTo, &k.Project, &k.Labels, &k.Focus,
			&k.Evening, &k.AddSubtask, &k.Edit, &k.Notes, &k.Energy, &k.Estimate, &k.Deadline, &k.Priority, &k.SetPriority, &k.Delete,
			&k.Duplicate, &k.Someday, &k.Subtasks, &k.Timer} {
			b.SetEnabled(false)
		}
	}
	k.Undo.SetEnabled(len(m.undo) > 0)
	k.Redo.SetEnabled(len(m.redo) > 0)
	k.Mark.SetEnabled(ok)
	k.Ask.SetEnabled(m.opt.Assistant != nil)
	k.Timer.SetEnabled(k.Timer.Enabled() && m.opt.Session != nil)
	marking := len(m.marks.on) > 0
	k.Unmark.SetEnabled(marking)
	k.CloseSearch.SetEnabled(m.searchOn && !marking)
	k.CloseView.SetEnabled(m.viewOn && !inSub && !marking)
	if marking {
		m.markedKeys(&k)
	}
	next := (m.view + 1) % numViews
	describe(&k.NextView, next.String())
	if m.compact {
		describe(&k.Compact, "roomy view")
	}
	return k
}

// markedKeys sets the keys for the marked tasks: what applies to some of
// them, and not what works on one task at a time.
func (m Model) markedKeys(k *keyMap) {
	ts := m.acting()
	some := func(is func(t api.Task) bool) bool { return slices.ContainsFunc(ts, is) }
	if some(func(t api.Task) bool { return t.DeletedAt != nil }) {
		return // in the Trash, where r restores them
	}
	if len(ts) > 1 {
		for _, b := range []*key.Binding{&k.Edit, &k.Notes, &k.AddSubtask, &k.AddHere, &k.Duplicate, &k.Timer} {
			b.SetEnabled(false)
		}
	}
	open := some(func(t api.Task) bool { return t.CompletedAt == nil })
	for _, b := range []*key.Binding{&k.Tomorrow, &k.Today, &k.MoveTo, &k.Focus, &k.Evening, &k.Someday} {
		b.SetEnabled(open)
	}
	// Not when a repeat brings each of them there anyway (repeats.go).
	now := m.today()
	for day, b := range map[string]*key.Binding{now.Format(time.DateOnly): &k.Today, now.AddDate(0, 0, 1).Format(time.DateOnly): &k.Tomorrow} {
		if open && !some(func(t api.Task) bool { return t.CompletedAt == nil && m.repeatRefusal(t, day) == "" }) {
			b.SetEnabled(false)
		}
	}
	k.Skip.SetEnabled(some(func(t api.Task) bool { _, _, recurring := t.OccurrenceKey(); return recurring && t.CompletedAt == nil }))
	k.StopRepeat.SetEnabled(some(func(t api.Task) bool { return t.IsSeries() && t.CompletedAt == nil }))
	checklist := func(t api.Task) bool {
		return canReopenSubtasks(t) && t.CompletedAt == nil && m.progress[t.ID].Total > 0
	}
	k.ReopenSubtasks.SetEnabled(some(checklist))
	// What the keys do, which the selected task may not say.
	help := func(b *key.Binding, all bool, yes, no string) {
		if all {
			describe(b, yes)
		} else {
			describe(b, no)
		}
	}
	help(&k.Complete, !open, "reopen", "complete")
	help(&k.ReopenSubtasks, !some(func(t api.Task) bool { return checklist(t) && !t.ReopenSubtasks }), "don't reopen", "reopen subtasks")
	help(&k.Focus, !some(func(t api.Task) bool { return !m.focusSet[t.ID] }), "unfocus", "focus")
	help(&k.Evening, !some(func(t api.Task) bool { return !t.Evening }), "not evening", "evening")
	help(&k.Someday, !some(func(t api.Task) bool { return !isSomeday(t) }), "not someday", "someday")
}

// shortHelp is the bottom bar, most useful first.
func (k keyMap) shortHelp() []key.Binding {
	return []key.Binding{k.Unmark, k.CloseSearch, k.CloseView, k.Back, k.Restore, k.Complete, k.AddHere, k.Today, k.Tomorrow, k.Skip, k.Subtasks, k.New, k.Undo, k.Redo, k.Focus, k.Evening, k.Search, k.Mark, k.Timer, k.GoViews, k.NextView, k.MoveTo, k.Project, k.Labels, k.Notes, k.Estimate, k.Energy, k.Deadline, k.StopRepeat, k.ReopenSubtasks, k.Ask}
}

type helpSection struct {
	title    string
	bindings []key.Binding
}

// goPlaces is the lists g goes to, in the order the ? list and g's prompt
// name them. (g s, for the settings, is in the ? list's View column.)
func (k keyMap) goPlaces() []key.Binding {
	return []key.Binding{k.GoInbox, k.GoToday, k.GoUpcoming, k.GoAnytime, k.GoSomeday, k.GoCompleted, k.GoTrash,
		k.GoLabels, k.GoProjects, k.GoViews, k.GoBuiltIn, k.GoTimer}
}

// fullHelp is the ? overlay; goPlaces follow it.
func (k keyMap) fullHelp() []helpSection {
	marks := []key.Binding{k.Mark, k.MarkDown, k.MarkAll}
	if k.marksApart {
		marks = []key.Binding{k.Mark, k.MarkDown, k.MarkUp, k.MarkAll}
	}
	return []helpSection{
		{"Task", []key.Binding{k.Complete, k.Today, k.Tomorrow, k.Skip, k.StopRepeat, k.ReopenSubtasks, k.Focus, k.Evening, k.Someday, k.MoveTo, k.Project, k.Labels}},
		{"Edit", []key.Binding{k.New, k.AddSubtask, k.Edit, k.Notes, k.Estimate, k.Deadline, k.Priority, k.Energy, k.Duplicate, k.Delete, k.Undo, k.Redo}},
		{"Move around", append([]key.Binding{k.Down, k.Up, k.Top, k.Bottom, k.PageDown, k.PageUp, k.Subtasks, k.Back}, marks...)},
		{"View", []key.Binding{k.NextView, k.Go, k.Search, k.Timer, k.Ask, k.Details, k.Compact, k.Refresh, k.GoSettings, k.Help, k.Quit}},
	}
}
