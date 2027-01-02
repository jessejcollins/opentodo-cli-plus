package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

const actionTimeout = 30 * time.Second

// run marks t as pending, with the effect of kind and label, and performs
// fn in the background.
func (m *Model) run(id string, kind effect, label string, fn func(ctx context.Context) actionMsg) tea.Cmd {
	action := m.nextAction()
	row := pendingRow{kind: kind, label: label, since: time.Now(), frame: m.frame, action: action}
	if m.batch == nil {
		row.saved = make(chan struct{})
	}
	if id != "" {
		m.pending[id] = row
	}
	if m.batch != nil { // forEach runs it, with the others
		m.batch.steps = append(m.batch.steps, batchStep{id: id, run: fn})
		return nil
	}
	m.inflight++
	m.actions = action
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		defer close(row.saved)
		res := fn(ctx)
		res.id, res.action = id, action
		return res
	}
}

func quote(t api.Task) string {
	title := t.Title
	if r := []rune(title); len(r) > 40 {
		title = string(r[:39]) + "…"
	}
	return "“" + title + "”"
}

// complete completes t and, unless the account keeps them open, its open
// subtasks. When t is the last open subtask of its parent, it then offers
// to complete the parent too, as OpenTodo does.
func (m *Model) complete(t api.Task) tea.Cmd {
	// Tasks already being completed are left to the action doing it.
	skip := map[string]bool{}
	for id, p := range m.pending {
		if p.kind == effDone {
			skip[id] = true
		}
	}
	leaving := map[string]bool{t.ID: true}
	if !t.IsSeries() && !m.snap.KeepOpenSubtasks {
		for _, sub := range m.snap.Descendants(t.ID) {
			if sub.CompletedAt == nil && !skip[sub.ID] {
				leaving[sub.ID] = true
				m.pending[sub.ID] = pendingRow{kind: effDone, label: "✓ done", since: time.Now(), action: m.nextAction()}
			}
		}
	}
	m.leave(leaving)
	parent, askParent := m.lastSubtaskOf(t, skip)

	// Subtasks that open again when t repeats must be saved first: one still on
	// its way would be completed for the next time.
	var first []chan struct{}
	if reopensSubtasks(t) {
		for _, sub := range m.snap.Descendants(t.ID) {
			if p, ok := m.pending[sub.ID]; ok && p.saved != nil {
				first = append(first, p.saved)
			}
		}
	}

	st, snap, now := m.st, m.snap, m.today()
	undoKey := keyName(m.keys.Undo)
	endSession := m.timerDone(leaving)
	cmd := m.run(t.ID, effDone, "✓ done", func(ctx context.Context) actionMsg {
		for _, saved := range first {
			select {
			case <-saved:
			case <-ctx.Done():
				return actionMsg{err: fmt.Errorf("complete %s: its subtasks are still being saved", quote(t))}
			}
		}
		res, err := st.Complete(ctx, snap, t, skip)
		if err != nil && res == nil {
			return actionMsg{err: fmt.Errorf("complete %s: %w", quote(t), err)}
		}
		undo := &undoEntry{desc: "complete " + quote(t), run: res.Undo}
		if err != nil {
			// Partly done: keep the undo for what was completed.
			return actionMsg{err: fmt.Errorf("complete %s: %w (%s undoes it)", quote(t), err, undoKey), keepUndo: undo}
		}
		ok := "Completed " + quote(t)
		if res.Subtasks > 0 {
			ok += " and " + plural(res.Subtasks, "subtask")
		}
		if res.Next != "" {
			ok += " · next " + agenda.DayTitle(res.Next, now)
		}
		if res.Reopened > 0 {
			ok += " · " + plural(res.Reopened, "subtask") + " open again"
		}
		return actionMsg{ok: ok + endSession(ctx), undo: undo}
	})
	if askParent && m.batch == nil {
		m.target = parent
		m.mode = modeConfirmParent
		m.ensureVisible()
	}
	return cmd
}

// lastSubtaskOf returns t's parent when completing t leaves the parent with
// no open subtask (skip holds those already being completed).
func (m *Model) lastSubtaskOf(t api.Task, skip map[string]bool) (api.Task, bool) {
	if t.ParentID == nil || t.IsSeries() {
		return api.Task{}, false
	}
	p, ok := m.byID[*t.ParentID]
	if !ok || p.CompletedAt != nil || p.DeletedAt != nil {
		return api.Task{}, false
	}
	if _, busy := m.pending[p.ID]; busy {
		return api.Task{}, false
	}
	for _, c := range agenda.Children(m.snap.Tasks, p.ID) {
		if c.ID != t.ID && c.CompletedAt == nil && !skip[c.ID] {
			return api.Task{}, false
		}
	}
	return p, true
}

// moveTo reschedules t as w asks: to another day, keeping its time of day, to
// another time, or both. A recurring series moves as a whole and repeats from
// its new date, with its deadline and start moved by as many days, as
// OpenTodo's app moves it.
func (m *Model) moveTo(t api.Task, w agenda.When) tea.Cmd {
	now := m.today()
	newDue := m.dueAfter(t, w)
	date := newDue.Date
	dayName := agenda.DayTitle(date, now)
	var at string // what was asked of the time of day, for the messages
	switch {
	case w.Time != "":
		at = " at " + w.Time
	case w.NoTime:
		at = ", with no time"
	}
	if t.Due != nil && *t.Due == newDue {
		return m.flash(quote(t)+" is already on "+strings.ToLower(dayName)+at, false)
	}
	if i := strings.Index(dayName, " · "); i > 0 {
		dayName = dayName[:i]
	}
	series := t.IsSeries() && t.Due != nil
	if series && m.snap != nil {
		if why := agenda.SeriesDateTaken(m.snap.Tasks, t, date); why != "" {
			return m.flash(seriesDateRefusal(t, dayName, why), true)
		}
	}
	after := t
	after.Due = &newDue
	m.stayPut(after, m.focus)
	fields, old := map[string]any{"due": newDue}, map[string]any{"due": nil} // nil clears on undo
	if t.Due != nil {
		old["due"] = *t.Due
	}
	ok := "Moved " + quote(t) + " to " + dayName + at
	if series {
		ok += ", and it repeats from there"
		shiftSeries(t, date, fields, old)
	}
	st := m.st
	return m.run(t.ID, effMove, strings.TrimSpace(dayName+" "+w.Time), func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, fields); err != nil {
			var e *api.Error
			if errors.As(err, &e) && e.Code == "series_date_taken" {
				return actionMsg{err: errors.New(seriesDateRefusal(t, dayName, takenState(e.Message)))}
			}
			return actionMsg{err: fmt.Errorf("move %s: %w", quote(t), err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "move " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, old)
			return err
		}}}
	})
}

// shiftSeries adds to fields what moving series t to date moves with it, its
// deadline and start by as many days, and to old what puts them back.
func shiftSeries(t api.Task, date string, fields, old map[string]any) {
	if t.Deadline != nil {
		fields["deadline"], old["deadline"] = agenda.ShiftDate(*t.Deadline, t.Due.Date, date), *t.Deadline
	}
	if t.Start != nil && *t.Start != "someday" {
		fields["start"], old["start"] = agenda.ShiftDate(*t.Start, t.Due.Date, date), *t.Start
	}
}

// takenState reads the state from the server's series_date_taken message.
func takenState(msg string) string {
	for _, s := range [][2]string{{"already done", "done"}, {"was skipped", "skipped"}, {"was moved", "moved"}} {
		if strings.Contains(msg, s[0]) {
			return s[1]
		}
	}
	return ""
}

// seriesDateRefusal explains why series t can't move to day: its occurrence
// there is done, skipped or already on its own, as a record (why), or, when the
// server refused and didn't say, one of those.
func seriesDateRefusal(t api.Task, day, why string) string {
	what := map[string]string{"done": "is already done", "skipped": "was skipped", "moved": "is already on its own (↻¹)"}[why]
	if what == "" {
		what = "is already done, skipped or on its own"
	}
	return "Can't move " + quote(t) + " to " + day + ": that day's occurrence " + what
}

// dueAfter is t's due once it is moved as w asks. A day alone keeps the time
// of day. A time alone keeps the day, or means today when t is overdue or has
// no date.
func (m *Model) dueAfter(t api.Task, w agenda.When) api.Due { return dueFor(t, w, m.today()) }

// dueFor is dueAfter with today given, for work done off the UI.
func dueFor(t api.Task, w agenda.When, today time.Time) api.Due {
	due := api.Due{Date: w.Date}
	if t.Due != nil {
		due.Time, due.TZ = t.Due.Time, t.Due.TZ
	}
	if due.Date == "" {
		due.Date = today.Format(time.DateOnly)
		if t.Due != nil && t.Due.Date > due.Date {
			due.Date = t.Due.Date
		}
	}
	switch {
	case w.Time != "":
		due.Time = w.Time
	case w.NoTime:
		due.Time, due.TZ = "", ""
	}
	return due
}

// stayPut keeps the selection in its section when a change takes the selected
// task out of it (overdue to today, to This Evening, to another day in
// Upcoming): the next task in place is selected. after is the task as the
// change leaves it, and focus today's focus then.
func (m *Model) stayPut(after api.Task, focus []string) {
	cur, ok := m.selected()
	if !ok || (cur.ID != after.ID && m.batch == nil) {
		return
	}
	group := ""
	if cur.ID == after.ID {
		group = m.lines[m.cursor].group
	} else if i := slices.IndexFunc(m.lines, func(l line) bool { return l.kind == lineTask && l.task.ID == after.ID }); i >= 0 {
		group = m.lines[i].group
	}
	if m.groupAfter(after, focus, group) != group {
		m.leave(map[string]bool{after.ID: true})
	}
}

// groupAfter is the group of the current view that t, changed, would be
// listed in with focus as today's focus, or "" when it would leave the view.
// from is the group it is in. A task's group depends only on itself and
// today's focus, so it is worked out for t alone (but see viewKeys).
func (m *Model) groupAfter(t api.Task, focus []string, from string) string {
	if len(m.sub) > 0 {
		return groupSubOpen // still a subtask of the task shown
	}
	if m.searchOn {
		return agenda.SearchKey // still a match: its name is the same
	}
	if m.viewOn {
		// A view can list a task in several groups: it stays where it is
		// selected when that is one of them.
		keys := m.viewKeys(t)
		if slices.Contains(keys, from) {
			return from
		}
		if len(keys) > 0 {
			return keys[0]
		}
		return ""
	}
	now := m.today()
	groups := agenda.Today([]api.Task{t}, now, focus)
	switch m.view {
	case viewInbox:
		// A date is a plan: the task leaves the Inbox, unless it is the
		// subtask of one that stays.
		if _, sub := m.parentOf(t); sub || agenda.InInbox(t) {
			return from
		}
		return ""
	case viewUpcoming:
		groups = agenda.Upcoming([]api.Task{t}, now, m.opt.UpcomingDays, focus)
	}
	for _, g := range groups {
		if len(g.Tasks) > 0 {
			return g.Key
		}
	}
	return ""
}

// moveToExpr moves t to a typed day, time or both. What agenda.ParseWhen
// can't read of the day goes to the server's date grammar: only those words
// are sent, never the title.
func (m *Model) moveToExpr(ts []api.Task, expr string) tea.Cmd {
	now := m.today()
	w, ok := agenda.ParseWhen(expr, now)
	if !ok {
		return m.flash(fmt.Sprintf("couldn't read %q as a date or time", expr), true)
	}
	if w.Rest == "" {
		return m.moveAll(ts, w)
	}
	c := m.st.API
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		res, err := c.ParseQuickAdd(ctx, "x "+w.Rest, now)
		if err != nil || res.Fields.Due == nil {
			return moveResolvedMsg{err: fmt.Errorf("couldn't read %q as a date", w.Rest)}
		}
		w.Date, w.Rest = res.Fields.Due.Date, ""
		if w.Time == "" && !w.NoTime {
			w.Time = res.Fields.Due.Time // "in 2 hours"
		}
		return moveResolvedMsg{tasks: ts, when: w}
	}
}

type moveResolvedMsg struct {
	tasks []api.Task
	when  agenda.When
	err   error
}

// moveAll reschedules every task of ts as w asks.
func (m *Model) moveAll(ts []api.Task, w agenda.When) tea.Cmd { return m.moveAllUnless(ts, w, nil) }

// moveAllUnless is moveAll, but for the tasks refuse gives a reason not to
// move: it is said instead.
func (m *Model) moveAllUnless(ts []api.Task, w agenda.When, refuse func(t api.Task) string) tea.Cmd {
	to := ""
	if w.Date != "" {
		to = agenda.DayTitle(w.Date, m.today())
		if i := strings.Index(to, " · "); i > 0 {
			to = to[:i]
		}
	}
	switch {
	case w.Time != "" && to != "":
		to += " at " + w.Time
	case w.Time != "":
		to = w.Time
	case w.NoTime && to != "":
		to += ", with no time"
	case w.NoTime:
		to = "no time"
	}
	return m.forEach(ts, "Moved %s to "+to, "move", func(t api.Task) tea.Cmd {
		if refuse != nil {
			if why := refuse(t); why != "" {
				return m.flash(why, true)
			}
		}
		return m.moveTo(t, w)
	})
}

func (m *Model) skip(t api.Task) tea.Cmd {
	seriesID, date, ok := t.OccurrenceKey()
	if !ok {
		return m.flash(quote(t)+" doesn't repeat; use t or s to move it instead", false)
	}
	m.leave(map[string]bool{t.ID: true})
	st, now := m.st, m.today()
	var oldDue any
	if t.Due != nil {
		oldDue = *t.Due
	}
	return m.run(t.ID, effMove, "↷ next", func(ctx context.Context) actionMsg {
		res, err := st.API.SkipOccurrence(ctx, seriesID, date)
		if err != nil {
			return actionMsg{err: fmt.Errorf("skip %s: %w", quote(t), err)}
		}
		msg := actionMsg{ok: "Skipped " + quote(t)}
		if res.ID == t.ID && t.IsSeries() {
			// The series moved on without a record: undo moves it back.
			if res.Due != nil {
				msg.ok += " · next " + agenda.DayTitle(res.Due.Date, now)
			}
			msg.undo = &undoEntry{desc: "skip " + quote(t), run: func(ctx context.Context) error {
				_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"due": oldDue})
				return err
			}}
		}
		return msg
	})
}

// stopRepeat clears t's repeat rule, as OpenTodo does: the task stays on its
// date, and what was done of the series stays done. Undo puts the rule back.
func (m *Model) stopRepeat(t api.Task) tea.Cmd {
	if !t.IsSeries() {
		if t.IsOccurrenceRecord() {
			return m.flash(quote(t)+" is one occurrence on its own: R works on the series", false)
		}
		return m.flash(quote(t)+" doesn't repeat", false)
	}
	st, rule := m.st, *t.Recurrence
	return m.run(t.ID, effEdit, "↻ none", func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"recurrence": nil}); err != nil {
			return actionMsg{err: fmt.Errorf("stop the repeat of %s: %w", quote(t), err)}
		}
		return actionMsg{ok: "Stopped the repeat of " + quote(t) + " · it was " + rule,
			undo: &undoEntry{desc: "repeat of " + quote(t), run: func(ctx context.Context) error {
				_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"recurrence": rule})
				return err
			}}}
	})
}

// setPriorityAll gives ts the priority p.
func (m *Model) setPriorityAll(ts []api.Task, p int) tea.Cmd {
	return m.forEach(ts, fmt.Sprintf("Priority %d for %%s", p), "priority of", func(t api.Task) tea.Cmd { return m.setPriority(t, p) })
}

func (m *Model) setPriority(t api.Task, p int) tea.Cmd {
	if t.Priority == p {
		return nil
	}
	st, old := m.st, t.Priority
	if old < 1 || old > 4 {
		old = 4
	}
	return m.run(t.ID, effEdit, fmt.Sprintf("p%d", p), func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"priority": p}); err != nil {
			return actionMsg{err: fmt.Errorf("set priority: %w", err)}
		}
		return actionMsg{ok: fmt.Sprintf("Priority %d for %s", p, quote(t)), undo: &undoEntry{desc: "priority", run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"priority": old})
			return err
		}}}
	})
}

// toggleFocus puts t in today's focus, or takes it out when it is in, as f does
// in OpenTodo: at most three tasks, kept in the order they were added. The
// change shows at once; undo puts the previous focus back.
//
// With several tasks, it puts in the ones that aren't, or takes them all out
// when they all are.
func (m *Model) toggleFocus(ts []api.Task) tea.Cmd {
	ts = slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return t.CompletedAt != nil })
	if len(ts) == 0 {
		return nil
	}
	what, is := quote(ts[0]), "is"
	if len(ts) > 1 {
		what, is = plural(len(ts), "task"), "are"
	}
	day := m.today().Format(time.DateOnly)
	before := slices.Clone(m.focus)
	next := slices.Clone(before)
	var ok string
	if !slices.ContainsFunc(ts, func(t api.Task) bool { return !m.focusSet[t.ID] }) {
		next = slices.DeleteFunc(next, func(id string) bool {
			return slices.ContainsFunc(ts, func(t api.Task) bool { return t.ID == id })
		})
		ok = what + " left today’s focus"
	} else {
		for _, t := range ts {
			if !m.focusSet[t.ID] {
				next = append(next, t.ID)
			}
		}
		if len(next) > store.FocusMax {
			msg := fmt.Sprintf("Today’s focus holds %d tasks. Take one out first.", store.FocusMax)
			if len(ts) > 1 {
				msg = fmt.Sprintf("Today’s focus holds %d tasks, and that would make %d.", store.FocusMax, len(next))
			}
			return m.flash(msg, true)
		}
		ok = what + " " + is + " in today’s focus"
	}
	// The selection stays where it is, as when a task is moved to another
	// day: it doesn't follow the task into the focus or out of it.
	leaving := map[string]bool{}
	for _, t := range ts {
		group := ""
		if i := slices.IndexFunc(m.lines, func(l line) bool { return l.kind == lineTask && l.task.ID == t.ID }); i >= 0 {
			group = m.lines[i].group
		}
		if m.groupAfter(t, next, group) != group {
			leaving[t.ID] = true
		}
	}
	m.stepOff(leaving)
	m.clearMarks()
	m.focusOverride, m.hasOverride = next, true
	m.rebuild()
	st := m.st
	// No pending mark: the task is already shown where it goes.
	return m.run("", effEdit, "", func(ctx context.Context) actionMsg {
		if err := st.SetFocus(ctx, day, next); err != nil {
			return actionMsg{err: fmt.Errorf("today’s focus: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "today’s focus", run: func(ctx context.Context) error {
			return st.SetFocus(ctx, day, before)
		}}}
	})
}

// deleteTask moves t and its subtasks to the Trash, as OpenTodo does.
func (m *Model) deleteTask(t api.Task) tea.Cmd {
	leaving := map[string]bool{t.ID: true}
	for _, sub := range m.snap.Descendants(t.ID) {
		leaving[sub.ID] = true
		m.pending[sub.ID] = pendingRow{kind: effDelete, label: "✗ deleting", since: time.Now(), action: m.nextAction()}
	}
	m.leave(leaving)
	st, snap := m.st, m.snap
	undoKey := keyName(m.keys.Undo)
	return m.run(t.ID, effDelete, "✗ deleting", func(ctx context.Context) actionMsg {
		res, err := st.Delete(ctx, snap, t)
		if err != nil && res == nil {
			return actionMsg{err: fmt.Errorf("delete %s: %w", quote(t), err)}
		}
		undo := &undoEntry{desc: "delete " + quote(t), run: res.Undo}
		if err != nil {
			return actionMsg{err: fmt.Errorf("delete %s: %w (%s undoes it)", quote(t), err, undoKey), keepUndo: undo}
		}
		ok := "Moved " + quote(t) + " to the Trash"
		if res.Subtasks > 0 {
			ok = "Moved " + quote(t) + " and " + plural(res.Subtasks, "subtask") + " to the Trash"
		}
		return actionMsg{ok: ok, undo: undo}
	})
}

// runUndo undoes the last change. What the undo itself changes is recorded,
// so that redo can put it back.
func (m *Model) runUndo() tea.Cmd {
	if len(m.undo) == 0 {
		return m.flash("Nothing to undo", false)
	}
	undoKey := keyName(m.keys.Undo)
	u := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	return m.run("", effEdit, "", func(ctx context.Context) actionMsg {
		ctx, journal := api.WithJournal(ctx)
		if err := u.run(ctx); err != nil {
			// Keep it, so ctrl+z can try again once the server answers.
			return actionMsg{err: fmt.Errorf("undo %s: %w (%s tries again)", u.desc, err, undoKey), keepUndo: &u, history: true}
		}
		msg := actionMsg{ok: "Undid " + u.desc, history: true}
		if !journal.Empty() {
			msg.redo = &redoEntry{undoEntry: undoEntry{desc: u.desc, run: journal.Reverse}, undo: u}
		}
		return msg
	})
}

// redoEntry is an undone change: running it makes the change again, and undo
// then undoes it.
type redoEntry struct {
	undoEntry
	undo undoEntry
}

// runRedo makes the change undone last again. A new change leaves nothing to
// redo.
func (m *Model) runRedo() tea.Cmd {
	if len(m.redo) == 0 {
		return m.flash("Nothing to redo", false)
	}
	redoKey := keyName(m.keys.Redo)
	r := m.redo[len(m.redo)-1]
	m.redo = m.redo[:len(m.redo)-1]
	return m.run("", effEdit, "", func(ctx context.Context) actionMsg {
		if err := r.run(ctx); err != nil {
			return actionMsg{err: fmt.Errorf("redo %s: %w (%s tries again)", r.desc, err, redoKey), redo: &r, history: true}
		}
		return actionMsg{ok: "Redid " + r.desc, undo: &r.undo, history: true}
	})
}

// create adds a task from a quick-add line, as a subtask of parent when it
// isn't nil. pv is the preview shown when enter was pressed; it is reused
// when it matches the line.
func (m *Model) create(line string, pv *previewState, parent *api.Task) tea.Cmd {
	st, snap, now := m.st, m.snap, m.today()
	// In Today a task typed without a date is for today; in the Inbox and in
	// Upcoming it gets what is typed and no more. A saved view isn't Today,
	// whichever list it was opened from.
	forToday := m.view == viewToday && !m.viewOn
	server := m.opt.ServerQuickAdd
	// In a project, a label or Someday, a new task goes there.
	place := m.placeDefaults()
	return m.run("", effEdit, "", func(ctx context.Context) actionMsg {
		var draft store.Draft
		switch {
		case pv != nil && pv.line == line && pv.err == nil:
			draft = pv.draft
		case server:
			p := parseServer(ctx, st, snap, line, now)
			draft = p.draft
		default:
			draft = parseLocal(snap, line, now).draft
		}
		if strings.TrimSpace(draft.Title) == "" {
			draft.Title = line
		}
		f := &draft.Fields
		var notes []string
		var fromPlace []api.QuickAddChip
		if parent != nil {
			// A subtask lives in its parent's project, and has no date
			// unless one is typed.
			if f.ProjectID != nil && ptrString(f.ProjectID) != ptrString(parent.ProjectID) {
				notes = append(notes, "subtasks stay in their parent’s project")
			}
			f.ProjectID = parent.ProjectID
			draft.ParentID = parent.ID
		} else if forToday && f.Due == nil && f.Start == nil && f.Sector == nil && f.Deadline == nil {
			f.Due = &api.Due{Date: now.Format(time.DateOnly)}
		} else {
			fromPlace = place.apply(f)
		}
		t, warnings, err := st.Create(ctx, snap, draft)
		if err != nil {
			if parent != nil {
				return actionMsg{err: fmt.Errorf("add subtask: %w", err)}
			}
			return actionMsg{err: fmt.Errorf("add task: %w", err)}
		}
		warnings = append(notes, warnings...)
		where := "the Inbox"
		switch {
		case f.Start != nil && *f.Start == "someday":
			where = "Someday"
		case f.Due != nil:
			where = agenda.DayTitle(f.Due.Date, now)
		case f.ProjectID != nil && snap != nil && snap.Projects[*f.ProjectID].Name != "":
			where = "#" + snap.Projects[*f.ProjectID].Name
		}
		ok := "Added “" + draft.Title + "” · " + where
		for _, c := range fromPlace { // what wasn't typed, unless where says it
			if c.Text != where {
				ok += " · " + c.Text
			}
		}
		if parent != nil {
			ok = "Added subtask “" + draft.Title + "” to " + quote(*parent)
			if f.Due != nil {
				ok += " · " + agenda.DayTitle(f.Due.Date, now)
			}
		}
		if len(warnings) > 0 {
			ok += " (" + strings.Join(warnings, "; ") + ")"
		}
		return actionMsg{ok: ok, selectID: t.ID, undo: &undoEntry{desc: "add “" + draft.Title + "”", run: func(ctx context.Context) error {
			return st.API.DeleteTask(ctx, t.ID)
		}}}
	})
}

func (m *Model) localPreview(line string) previewState {
	return parseLocal(m.snap, line, m.today())
}

func parseLocal(snap *store.Snapshot, line string, now time.Time) previewState {
	var projects, labels []quickadd.Name
	if snap != nil {
		projects, labels = snap.ProjectNames, snap.LabelNames
	}
	r := quickadd.Parse(line, now, projects, labels)
	return previewState{line: line, draft: store.Draft{Title: r.Title, Fields: r.Fields}, chips: r.Chips, ruleDate: r.RuleDate}
}

func parseServer(ctx context.Context, st *store.Store, snap *store.Snapshot, line string, now time.Time) previewState {
	res, err := st.API.ParseQuickAdd(ctx, line, now)
	if err != nil {
		p := parseLocal(snap, line, now)
		p.err = err
		return p
	}
	return previewState{line: line, draft: store.Draft{Title: res.Title, Fields: res.Fields}, chips: res.Chips}
}

func (m *Model) serverPreview(seq int, line string) tea.Cmd {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	st, snap, now := m.st, m.snap, m.today()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		p := parseServer(ctx, st, snap, line, now)
		p.err = nil // fell back to the local parser; still a usable preview
		return previewMsg{seq: seq, res: p}
	}
}

func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
