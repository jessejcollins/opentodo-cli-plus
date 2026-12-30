package tui

import (
	"cmp"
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

// Editing: F2 opens a task's title, and the line is read as quick-add reads
// a new task, so a date, p1, #project, @label and the rest typed into it
// change the task too.

// editPlan is what an edited line changes in a task.
type editPlan struct {
	title   string              // the new title, "" when it stays
	patch   map[string]any      // fields written in one request
	unpatch map[string]any      // what puts them back
	labels  []api.QuickAddLabel // labels to add; one without an ID is created
	project *string             // the project to move to ("" for the Inbox), nil to stay
	changes []string            // what changes, for the message
	notes   []string            // what was typed that editing leaves alone
	day     string              // the change of a new date or time, for a plan's
}

func (p editPlan) empty() bool {
	return p.title == "" && len(p.patch) == 0 && len(p.labels) == 0 && p.project == nil
}

// set has the field written as v, with old to put back, and says so.
func (p *editPlan) set(field string, v, old any, change string) {
	p.patch[field], p.unpatch[field] = v, old
	p.changes = append(p.changes, change)
}

// setDue reschedules t as w asks, a series with its deadline and start.
func (p *editPlan) setDue(t api.Task, w agenda.When, snap *store.Snapshot, today time.Time) error {
	due := dueFor(t, w, today)
	if t.Due != nil && *t.Due == due {
		return nil
	}
	day := agenda.DayTitle(due.Date, today)
	if i := strings.Index(day, " · "); i > 0 {
		day = day[:i]
	}
	if t.IsSeries() && t.Due != nil {
		if snap != nil {
			if why := agenda.SeriesDateTaken(snap.Tasks, t, due.Date); why != "" {
				return errors.New(seriesDateRefusal(t, day, why))
			}
		}
		shiftSeries(t, due.Date, p.patch, p.unpatch)
	}
	var old any // nil: no date, after undo too
	if t.Due != nil {
		old = *t.Due
	}
	if due.Time != "" {
		day += " at " + due.Time
	}
	p.set("due", due, old, day)
	return nil
}

// planEdit works out what draft, a parsed line, changes in t. A line with no
// title left (only `tomorrow p1`, say) keeps the title.
func planEdit(t api.Task, d store.Draft, snap *store.Snapshot, today time.Time) (editPlan, error) {
	p := editPlan{patch: map[string]any{}, unpatch: map[string]any{}}
	set := p.set
	f := d.Fields

	if title := strings.TrimSpace(d.Title); title != "" && title != t.Title {
		p.title = title
	}
	if f.Due != nil {
		if err := p.setDue(t, agenda.When{Date: f.Due.Date, Time: f.Due.Time}, snap, today); err != nil {
			return p, err
		}
	}
	if f.Deadline != nil && *f.Deadline != deadlineOf(t) {
		set("deadline", *f.Deadline, orNull(t.Deadline), "deadline "+agenda.DayTitle(*f.Deadline, today))
	}
	if f.Priority != nil {
		old := t.Priority
		if old < 1 || old > 4 {
			old = 4
		}
		if *f.Priority != old {
			set("priority", *f.Priority, old, fmt.Sprintf("p%d", *f.Priority))
		}
	}
	if f.Energy != nil && *f.Energy != energyOf(t) {
		set("energy", *f.Energy, orNull(t.Energy), energyMark(*f.Energy))
	}
	if f.Estimate != nil && (t.Estimate == nil || *t.Estimate != *f.Estimate) {
		var old any
		if t.Estimate != nil && *t.Estimate > 0 {
			old = *t.Estimate
		}
		set("estimate_minutes", *f.Estimate, old, "◷ "+formatMinutes(*f.Estimate))
	}
	if f.Recurrence != nil && *f.Recurrence != ptrString(t.Recurrence) {
		set("recurrence", *f.Recurrence, orNull(t.Recurrence), *f.Recurrence)
	}
	// What only the server's parser reads.
	if f.Start != nil && *f.Start != ptrString(t.Start) {
		set("start", *f.Start, orNull(t.Start), "start "+*f.Start)
	}
	if f.Evening != nil && *f.Evening != t.Evening {
		change := "this evening"
		if !*f.Evening {
			change = "not this evening"
		}
		set("evening", *f.Evening, t.Evening, change)
	}
	if f.DayPart != nil && *f.DayPart != ptrString(t.DayPart) {
		set("day_part", *f.DayPart, orNull(t.DayPart), *f.DayPart)
	}
	if f.Sector != nil && *f.Sector != ptrString(t.Sector) {
		set("sector", *f.Sector, orNull(t.Sector), *f.Sector)
	}

	for _, l := range f.Labels {
		if l.ID != "" && slices.Contains(t.Labels, l.ID) {
			continue
		}
		p.labels = append(p.labels, l)
		p.changes = append(p.changes, "@"+l.Name)
	}
	if f.ProjectID != nil && *f.ProjectID != currentProject(t) {
		p.project = f.ProjectID
		name := "the Inbox"
		if snap != nil {
			if pr, ok := snap.Projects[*f.ProjectID]; ok {
				name = "#" + pr.Name
			}
		}
		p.changes = append(p.changes, name)
	}

	if len(f.Reminders) > 0 {
		p.notes = append(p.notes, "reminders are added in OpenTodo")
	}
	if len(f.Links) > 0 {
		p.notes = append(p.notes, "links are added in OpenTodo")
	}
	return p, nil
}

// editTask saves an edited line: the title, and whatever else the line sets.
// pv is the preview shown when enter was pressed; it is reused when it
// matches the line. One undo puts everything back.
func (m *Model) editTask(t api.Task, line string, pv *previewState) tea.Cmd {
	st, snap, now := m.st, m.snap, m.today()
	server := m.opt.ServerQuickAdd
	kind, label := m.editEffect(t, line, pv)
	undoKey := keyName(m.keys.Undo)
	return m.run(t.ID, kind, label, func(ctx context.Context) actionMsg {
		var parsed previewState
		switch {
		case pv != nil && pv.line == line && pv.err == nil:
			parsed = *pv
		case server:
			parsed = parseServer(ctx, st, snap, line, now)
		default:
			parsed = parseEditLocal(snap, t, line, now)
		}
		plan, err := planEdit(t, parsed.draft, snap, now)
		if err != nil {
			return actionMsg{err: err}
		}
		if plan.empty() {
			return actionMsg{ok: "Nothing to change in " + quote(t)}
		}

		return applyEdit(ctx, st, snap, t, plan, undoKey)
	})
}

// applyEdit writes plan to t. One undo puts everything back; undoKey is the
// key that does it.
func applyEdit(ctx context.Context, st *store.Store, snap *store.Snapshot, t api.Task, plan editPlan, undoKey string) actionMsg {
	// Each step that is done adds its undo; one entry runs them backward.
	var undos []func(context.Context) error
	undo := &undoEntry{desc: "edit of " + quote(t), run: func(ctx context.Context) error {
		var errs []error
		for i := len(undos) - 1; i >= 0; i-- {
			if err := undos[i](ctx); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}}
	fail := func(err error) actionMsg {
		err = fmt.Errorf("edit %s: %w", quote(t), err)
		if len(undos) == 0 {
			return actionMsg{err: err}
		}
		return actionMsg{err: fmt.Errorf("%w (%s undoes the rest)", err, undoKey), keepUndo: undo}
	}

	if len(plan.labels) > 0 {
		ids := append([]string{}, t.Labels...) // never nil: null isn't a list of labels
		for _, l := range plan.labels {
			id := l.ID
			if id == "" {
				created, err := st.CreateLabel(ctx, l.Name)
				if err != nil {
					return fail(fmt.Errorf("create label @%s: %w", l.Name, err))
				}
				id = created.ID
			}
			ids = append(ids, id)
		}
		plan.patch["labels"], plan.unpatch["labels"] = ids, append([]string{}, t.Labels...)
	}

	// The project first: moving into or out of a shared project rewrites
	// the title in that project's form, and the new title follows.
	cur := t
	if plan.project != nil {
		res, err := st.MoveToProject(ctx, snap, t, *plan.project)
		if res != nil {
			undos = append(undos, res.Undo)
		}
		if err != nil {
			return fail(err)
		}
		cur.ProjectID = nil
		if *plan.project != "" {
			cur.ProjectID = plan.project
		}
		if res.Detached {
			plan.notes = append(plan.notes, "no longer a subtask")
		}
	}
	if len(plan.patch) > 0 {
		if _, err := st.API.UpdateTask(ctx, t.ID, plan.patch); err != nil {
			return fail(err)
		}
		undos = append(undos, func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, plan.unpatch)
			return err
		})
	}
	title := t.Title
	if plan.title != "" {
		if err := st.Rename(ctx, snap, cur, plan.title); err != nil {
			return fail(err)
		}
		undos = append(undos, func(ctx context.Context) error { return st.Rename(ctx, snap, cur, t.Title) })
		title = plan.title
	}

	ok := "Renamed to “" + title + "”"
	if len(plan.changes) > 0 {
		ok = "Updated “" + title + "”: " + strings.Join(plan.changes, ", ")
		if plan.title != "" {
			ok = "Updated and renamed “" + title + "”: " + strings.Join(plan.changes, ", ")
		}
	}
	if len(plan.notes) > 0 {
		ok += " (" + strings.Join(plan.notes, "; ") + ")"
	}
	return actionMsg{ok: ok, undo: undo}
}

// parseEditLocal reads t's edited line with the local parser. Quick-add keeps
// a first word that is a date ("fri p2", "1/1 every year") as the title of a
// new task; when editing, it is the date, and the title stays. A task whose
// title is such a word ("Friday") keeps it: "Friday p2" only sets p2.
func parseEditLocal(snap *store.Snapshot, t api.Task, line string, now time.Time) previewState {
	p := parseLocal(snap, line, now)
	if p.draft.Title != t.Title {
		if q := parseLocal(snap, "· "+line, now); q.draft.Title == "·" && len(q.chips) > 0 {
			q.line, q.draft.Title = line, ""
			p = q
		}
	}
	if p.ruleDate && t.Due != nil {
		p.fitRule(*t.Due, now)
	}
	return p
}

// fitRule puts a task due on old on a date of the repeat rule typed for it: the
// one it has, if the rule falls on it, or else the first from that day or
// from today on, whichever is later.
func (p *previewState) fitRule(old api.Due, now time.Time) {
	f := &p.draft.Fields
	day, err := time.Parse(time.DateOnly, old.Date)
	if err != nil {
		return
	}
	clock := f.Due.Time // typed, or "" to keep the task's
	date := quickadd.FirstDate(*f.Recurrence, day)
	if today := now.Format(time.DateOnly); date != old.Date && old.Date <= today {
		from := now
		if c := cmp.Or(clock, old.Time); c != "" && c < now.Format("15:04") {
			from = now.AddDate(0, 0, 1)
		}
		date = quickadd.FirstDate(*f.Recurrence, from)
	}
	isDue := func(c api.QuickAddChip) bool { return c.Kind == "due" }
	if date == old.Date && clock == "" {
		f.Due = nil
		p.chips = slices.DeleteFunc(p.chips, isDue)
		return
	}
	f.Due = &api.Due{Date: date, Time: clock}
	if i := slices.IndexFunc(p.chips, isDue); i >= 0 {
		p.chips[i] = quickadd.DueChip(*f.Due, now)
	}
}

// orNull is *p, or nil (JSON null) when p is nil or empty.
func orNull(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}

// editEffect is the row effect for saving line as t's edit: a move when the
// line gives it another date or project, as far as can be told before the
// server has read it, else a change in place.
func (m *Model) editEffect(t api.Task, line string, pv *previewState) (effect, string) {
	var d store.Draft
	switch {
	case pv != nil && pv.line == line && pv.err == nil:
		d = pv.draft
	case !m.opt.ServerQuickAdd:
		d = parseEditLocal(m.snap, t, line, m.today()).draft
	default:
		return effEdit, "✎"
	}
	if f := d.Fields; f.Due != nil {
		return effMove, shortDate(f.Due.Date, m.today())
	} else if f.ProjectID != nil && *f.ProjectID != currentProject(t) {
		return effMove, m.projectName(f.ProjectID)
	}
	return effEdit, "✎"
}
