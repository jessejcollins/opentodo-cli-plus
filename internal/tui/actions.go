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

// run marks t as pending with label and performs fn in the background.
func (m *Model) run(id, label string, fn func(ctx context.Context) actionMsg) tea.Cmd {
	if id != "" {
		m.pending[id] = label
	}
	m.inflight++
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		res := fn(ctx)
		res.id = id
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

func (m *Model) complete(t api.Task) tea.Cmd {
	m.advance()
	st, now := m.st, m.today()
	return m.run(t.ID, "✓ done", func(ctx context.Context) actionMsg {
		res, err := st.API.CompleteTask(ctx, t.ID)
		if err != nil {
			return actionMsg{err: fmt.Errorf("complete %s: %w", quote(t), err)}
		}
		ok := "Completed " + quote(t)
		undo := &undoEntry{desc: "complete " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"completed_at": nil})
			return err
		}}
		if t.IsSeries() && res.CompletedAt == nil && t.Due != nil {
			if res.Due != nil {
				ok += " · next " + agenda.DayTitle(res.Due.Date, now)
			}
			// The series moved on and a done record was written for the
			// occurrence: undo reopens that record, as the app does.
			oldDate := t.Due.Date
			undo.run = func(ctx context.Context) error {
				return reopenRecord(ctx, st, t.ID, oldDate)
			}
		}
		return actionMsg{ok: ok, undo: undo}
	})
}

func reopenRecord(ctx context.Context, st *store.Store, seriesID, date string) error {
	tasks, err := st.API.Tasks(ctx)
	if err != nil {
		return err
	}
	for _, r := range tasks {
		if r.SeriesID != nil && *r.SeriesID == seriesID && r.OccurrenceDate != nil && *r.OccurrenceDate == date && r.CompletedAt != nil {
			_, err := st.API.UpdateTask(ctx, r.ID, map[string]any{"completed_at": nil})
			return err
		}
	}
	return errors.New("couldn't find the completed occurrence to reopen")
}

// moveTo reschedules t to date (YYYY-MM-DD), keeping its time of day. For a
// recurring series only the current occurrence moves; the series goes on.
func (m *Model) moveTo(t api.Task, date string) tea.Cmd {
	now := m.today()
	if t.Due != nil && t.Due.Date == date {
		return m.flash(quote(t)+" is already on "+strings.ToLower(agenda.DayTitle(date, now)), false)
	}
	dayName := agenda.DayTitle(date, now)
	if i := strings.Index(dayName, " · "); i > 0 {
		dayName = dayName[:i]
	}
	// The selection stays in its section: when the task leaves it (overdue
	// to today, or another day in Upcoming), select the next task in place.
	if cur, ok := m.selected(); ok && cur.ID == t.ID && m.groupAfter(t, date) != m.lines[m.cursor].group {
		m.advance()
	}
	newDue := api.Due{Date: date}
	if t.Due != nil {
		newDue.Time, newDue.TZ = t.Due.Time, t.Due.TZ
	}
	var oldDue any // nil clears the due date on undo
	if t.Due != nil {
		oldDue = *t.Due
	}
	st := m.st
	return m.run(t.ID, "→ "+dayName, func(ctx context.Context) actionMsg {
		ok := "Moved " + quote(t) + " to " + dayName
		if t.IsSeries() && t.Due != nil {
			rec, err := st.API.UpdateOccurrence(ctx, t.ID, t.Due.Date, map[string]any{"due": newDue})
			if err != nil {
				return actionMsg{err: fmt.Errorf("move %s: %w", quote(t), err)}
			}
			return actionMsg{ok: ok + " (this occurrence)", undo: &undoEntry{desc: "move " + quote(t), run: func(ctx context.Context) error {
				_, err := st.API.UpdateTask(ctx, rec.ID, map[string]any{"due": oldDue})
				return err
			}}}
		}
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"due": newDue}); err != nil {
			return actionMsg{err: fmt.Errorf("move %s: %w", quote(t), err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "move " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"due": oldDue})
			return err
		}}}
	})
}

// groupAfter is the group of the current view t would be listed in once due
// on date, or "" when it would leave the view. A task's group depends only on
// itself and today's focus, so it is worked out for t alone.
func (m *Model) groupAfter(t api.Task, date string) string {
	if m.searchOn {
		return agenda.SearchKey // still a match: moving doesn't change the name
	}
	due := api.Due{Date: date}
	if t.Due != nil {
		due.Time, due.TZ = t.Due.Time, t.Due.TZ
	}
	t.Due = &due
	now := m.today()
	groups := agenda.Today([]api.Task{t}, now, m.focus)
	if m.view == viewUpcoming {
		groups = agenda.Upcoming([]api.Task{t}, now, m.opt.UpcomingDays, m.focus)
	}
	for _, g := range groups {
		if len(g.Tasks) > 0 {
			return g.Key
		}
	}
	return ""
}

// moveToExpr moves t to a typed date: a short form parsed here, otherwise
// the server's date grammar (only the date expression is sent, never the title).
func (m *Model) moveToExpr(t api.Task, expr string) tea.Cmd {
	now := m.today()
	if d, ok := agenda.ParseDate(expr, now); ok {
		return m.moveTo(t, d)
	}
	c := m.st.API
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		res, err := c.ParseQuickAdd(ctx, "x "+expr, now)
		if err != nil || res.Fields.Due == nil {
			return moveResolvedMsg{task: t, err: fmt.Errorf("couldn't read %q as a date", expr)}
		}
		return moveResolvedMsg{task: t, date: res.Fields.Due.Date}
	}
}

type moveResolvedMsg struct {
	task api.Task
	date string
	err  error
}

func (m *Model) skip(t api.Task) tea.Cmd {
	seriesID, date, ok := t.OccurrenceKey()
	if !ok {
		return m.flash(quote(t)+" doesn't repeat; use t or m to move it instead", false)
	}
	m.advance()
	st, now := m.st, m.today()
	var oldDue any
	if t.Due != nil {
		oldDue = *t.Due
	}
	return m.run(t.ID, "↷ skipped", func(ctx context.Context) actionMsg {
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

func (m *Model) setPriority(t api.Task, p int) tea.Cmd {
	if t.Priority == p {
		return nil
	}
	st, old := m.st, t.Priority
	if old < 1 || old > 4 {
		old = 4
	}
	return m.run(t.ID, fmt.Sprintf("p%d", p), func(ctx context.Context) actionMsg {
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
func (m *Model) toggleFocus(t api.Task) tea.Cmd {
	if t.CompletedAt != nil {
		return nil
	}
	day := m.today().Format(time.DateOnly)
	before := slices.Clone(m.focus)
	var next []string
	var ok string
	if m.focusSet[t.ID] {
		next = slices.DeleteFunc(slices.Clone(before), func(id string) bool { return id == t.ID })
		ok = quote(t) + " left today’s focus"
	} else {
		if len(before) >= store.FocusMax {
			return m.flash(fmt.Sprintf("Today’s focus holds %d tasks. Take one out first.", store.FocusMax), true)
		}
		next = append(slices.Clone(before), t.ID)
		ok = quote(t) + " is in today’s focus"
	}
	m.focusOverride, m.hasOverride = next, true
	m.rebuild()
	st := m.st
	// No pending mark: the task is already shown where it goes.
	return m.run("", "", func(ctx context.Context) actionMsg {
		if err := st.SetFocus(ctx, day, next); err != nil {
			return actionMsg{err: fmt.Errorf("today’s focus: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "today’s focus", run: func(ctx context.Context) error {
			return st.SetFocus(ctx, day, before)
		}}}
	})
}

func (m *Model) rename(t api.Task, title string) tea.Cmd {
	st, snap := m.st, m.snap
	return m.run(t.ID, "✎", func(ctx context.Context) actionMsg {
		if err := st.Rename(ctx, snap, t, title); err != nil {
			return actionMsg{err: fmt.Errorf("rename: %w", err)}
		}
		return actionMsg{ok: "Renamed to “" + title + "”", undo: &undoEntry{desc: "rename", run: func(ctx context.Context) error {
			return st.Rename(ctx, snap, t, t.Title)
		}}}
	})
}

func (m *Model) deleteTask(t api.Task) tea.Cmd {
	m.advance()
	st := m.st
	return m.run(t.ID, "✗ deleting", func(ctx context.Context) actionMsg {
		if err := st.API.DeleteTask(ctx, t.ID); err != nil {
			return actionMsg{err: fmt.Errorf("delete %s: %w", quote(t), err)}
		}
		return actionMsg{ok: "Moved " + quote(t) + " to the Trash", undo: &undoEntry{desc: "delete " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"deleted_at": nil})
			return err
		}}}
	})
}

func (m *Model) runUndo() tea.Cmd {
	if len(m.undo) == 0 {
		return m.flash("Nothing to undo", false)
	}
	u := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	return m.run("", "", func(ctx context.Context) actionMsg {
		if err := u.run(ctx); err != nil {
			return actionMsg{err: fmt.Errorf("undo %s: %w", u.desc, err)}
		}
		return actionMsg{ok: "Undid " + u.desc}
	})
}

// create adds a task from a quick-add line. pv is the preview shown when
// enter was pressed; it is reused when it matches the line.
func (m *Model) create(line string, pv *previewState) tea.Cmd {
	st, snap, now, view := m.st, m.snap, m.today(), m.view
	server := m.opt.ServerQuickAdd
	return m.run("", "", func(ctx context.Context) actionMsg {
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
		if view == viewToday && f.Due == nil && f.Start == nil && f.Sector == nil && f.Deadline == nil {
			f.Due = &api.Due{Date: now.Format(time.DateOnly)}
		}
		t, warnings, err := st.Create(ctx, snap, draft)
		if err != nil {
			return actionMsg{err: fmt.Errorf("add task: %w", err)}
		}
		where := "the Inbox"
		switch {
		case f.Due != nil:
			where = agenda.DayTitle(f.Due.Date, now)
		case f.ProjectID != nil && snap != nil:
			where = "#" + snap.Projects[*f.ProjectID].Name
		}
		ok := "Added “" + draft.Title + "” · " + where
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
	return previewState{line: line, draft: store.Draft{Title: r.Title, Fields: r.Fields}, chips: r.Chips}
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

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
