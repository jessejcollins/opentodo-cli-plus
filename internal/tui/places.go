package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Places: g n, g o, g c, g x, g l and g P open OpenTodo's other built-in
// lists (Anytime, Someday, Completed, the Trash, a label's tasks and a
// project's tasks), and g V otclip's own views (builtin.go), in place of the
// list, the way a saved view opens: esc goes back. Each is shown as a view
// whose id starts with placePrefix.
const (
	placePrefix    = "place:"
	placeAnytime   = placePrefix + "anytime"
	placeSomeday   = placePrefix + "someday"
	placeCompleted = placePrefix + "completed"
	placeTrash     = placePrefix + "trash"
	placeLabel     = placePrefix + "label:"   // then the label's id
	placeProject   = placePrefix + "project:" // then the project's id
	placeBuiltIn   = placePrefix + "view:"    // then the built-in view's id
)

// Kinds of the place pickers (pickKind); "" is the saved views'.
const (
	pickLabels   = "labels"
	pickProjects = "projects"
	pickBuiltIn  = "builtin"
)

func isPlace(id string) bool { return strings.HasPrefix(id, placePrefix) }

// isByDayPlace reports whether id is a list that goes by day: a label's, a
// project's and most built-in views.
func isByDayPlace(id string) bool {
	if v, ok := builtInByID(id); ok {
		return !v.byProject
	}
	return strings.HasPrefix(id, placeLabel) || strings.HasPrefix(id, placeProject)
}

// placeView is the place id as a view, or false when its label or project is
// gone.
func (m Model) placeView(id string) (api.View, bool) {
	var name string
	switch {
	case id == placeAnytime:
		name = "Anytime"
	case id == placeSomeday:
		name = "Someday"
	case id == placeCompleted:
		name = "Completed"
	case id == placeTrash:
		name = "Trash"
	case strings.HasPrefix(id, placeLabel):
		l, ok := m.snap.Labels[strings.TrimPrefix(id, placeLabel)]
		if !ok {
			return api.View{}, false
		}
		name = "@" + l.Name
	case strings.HasPrefix(id, placeProject):
		p, ok := m.snap.Projects[strings.TrimPrefix(id, placeProject)]
		if !ok {
			return api.View{}, false
		}
		name = "#" + p.Name
	default:
		v, ok := builtInByID(id)
		if !ok {
			return api.View{}, false
		}
		name = v.name
	}
	return api.View{ID: id, Name: name}, true
}

// evalPlace lists the place id from tasks.
func (m Model) evalPlace(id string, tasks []api.Task) viewResult {
	var res viewResult
	projects := m.snap.Projects
	switch {
	case id == placeAnytime:
		res.groups, res.empty = agenda.Anytime(tasks, projects, m.meID()), "Nothing in Anytime: every open task has a date"
		for _, p := range projects {
			if p.OutOfAnytime {
				res.empty += " or is in a project kept out of it"
				break
			}
		}
	case id == placeSomeday:
		res.groups, res.empty = agenda.Someday(tasks, projects, m.meID()), "Nothing in Someday: n parks a task here"
	case id == placeCompleted:
		res.groups, res.empty = agenda.Completed(tasks, m.today()), "Nothing completed yet"
	case id == placeTrash:
		res.empty = "Loading the Trash…"
		if m.snap.TrashLoaded {
			res.groups, res.empty = agenda.Trash(m.snap.Trash), "The Trash is empty"
		}
	case strings.HasPrefix(id, placeLabel):
		lid := strings.TrimPrefix(id, placeLabel)
		res.groups, res.empty = agenda.LabelGroups(tasks, lid, m.today()), "No open task has @"+m.snap.Labels[lid].Name
	case strings.HasPrefix(id, placeProject):
		p := projects[strings.TrimPrefix(id, placeProject)]
		res.groups = agenda.ProjectGroups(tasks, p.ID, m.today())
		res.empty = "Nothing open in #" + p.Name + ": " + keyName(m.keys.New) + " adds a task here"
	default:
		if v, ok := builtInByID(id); ok {
			res.groups = m.evalBuiltIn(v, tasks)
		}
	}
	res.open = countTasks(res.groups)
	return res
}

// meID is the account's own id, for telling tasks assigned to others.
func (m Model) meID() string {
	if m.st != nil && m.st.Me != nil {
		return m.st.Me.User.ID
	}
	return ""
}

// inTrash reports whether the Trash is shown.
func (m Model) inTrash() bool { return m.viewOn && m.viewID == placeTrash && len(m.sub) == 0 }

// openPlace shows the place id; the Trash is loaded on the way in.
func (m *Model) openPlace(id string) tea.Cmd {
	m.openView(id)
	if id == placeTrash {
		return m.load()
	}
	return nil
}

// openPlacePicker lists the labels or the open projects to choose from, each
// with its number of open tasks.
func (m *Model) openPlacePicker(kind string) tea.Cmd {
	if m.snap == nil {
		return nil
	}
	tasks := agenda.WithoutKept(m.snap.Tasks)
	open := func(match func(t api.Task) bool) int {
		n := 0
		for _, t := range tasks {
			if t.CompletedAt == nil && t.DeletedAt == nil && match(t) {
				n++
			}
		}
		return n
	}
	var picks []pick
	switch kind {
	case pickLabels:
		for _, l := range m.snap.Labels {
			picks = append(picks, pick{id: placeLabel + l.ID, name: l.Name, position: l.Position,
				count: open(func(t api.Task) bool { return slices.Contains(t.Labels, l.ID) })})
		}
		if len(picks) == 0 {
			return m.flash("No labels yet: @name in a new task makes one", false)
		}
		slices.SortStableFunc(picks, func(a, b pick) int {
			return cmp.Or(cmp.Compare(a.position, b.position), cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)))
		})
	case pickProjects:
		for _, p := range m.projectPicks()[1:] { // not the Inbox: g i goes there
			pid := p.id
			p.count = open(func(t api.Task) bool { return ptrString(t.ProjectID) == pid })
			p.id = placeProject + pid
			picks = append(picks, p)
		}
		if len(picks) == 0 {
			return m.flash("No projects yet", false)
		}
	}
	m.picks, m.pickSel, m.pickKind = picks, 0, kind
	for i, p := range picks {
		if m.viewOn && p.id == m.viewID {
			m.pickSel = i
		}
	}
	return m.startInput(modePickView, "", "type to filter")
}

// placeDefaults is what a new task gets from the place it is added in, as in
// OpenTodo: the project or label shown, or Someday.
type placeDefaults struct {
	project, projectName string
	label, labelName     string
	someday              bool
}

func (m Model) placeDefaults() placeDefaults {
	var d placeDefaults
	if !m.viewOn || len(m.sub) > 0 || m.snap == nil {
		return d
	}
	if id, ok := strings.CutPrefix(m.viewID, placeProject); ok {
		d.project, d.projectName = id, m.snap.Projects[id].Name
	}
	if id, ok := strings.CutPrefix(m.viewID, placeLabel); ok {
		d.label, d.labelName = id, m.snap.Labels[id].Name
	}
	d.someday = m.viewID == placeSomeday
	return d
}

// apply gives a new task's fields what the line doesn't set itself, and
// returns a chip for each thing it added. A typed project or date wins;
// labels add up.
func (d placeDefaults) apply(f *api.QuickAddFields) []api.QuickAddChip {
	var chips []api.QuickAddChip
	if d.project != "" && f.ProjectID == nil {
		f.ProjectID = &d.project
		chips = append(chips, api.QuickAddChip{Kind: "project", Text: "#" + d.projectName})
	}
	if d.label != "" && !slices.ContainsFunc(f.Labels, func(l api.QuickAddLabel) bool { return l.ID == d.label }) {
		f.Labels = append(slices.Clone(f.Labels), api.QuickAddLabel{ID: d.label, Name: d.labelName})
		chips = append(chips, api.QuickAddChip{Kind: "label", Text: "@" + d.labelName})
	}
	if d.someday && f.Due == nil && f.Start == nil {
		start := "someday"
		f.Start = &start
		chips = append(chips, api.QuickAddChip{Kind: "start", Text: "Someday"})
	}
	return chips
}

// hint says in words what apply does; "" when the place adds nothing.
func (d placeDefaults) hint() string {
	switch {
	case d.project != "":
		return "goes in #" + d.projectName + " unless you type another #project"
	case d.label != "":
		return "gets @" + d.labelName + ", and any other @label you type"
	case d.someday:
		return "is parked in Someday unless you type a date"
	}
	return ""
}

// restore takes t out of the Trash, with the subtasks deleted along with it.
func (m *Model) restore(t api.Task) tea.Cmd {
	ids := []string{t.ID}
	leaving := map[string]bool{t.ID: true}
	for _, x := range trashedWith(m.snap.Trash, t) {
		ids = append(ids, x.ID)
		leaving[x.ID] = true
	}
	m.leave(leaving)
	st := m.st
	undoKey := keyName(m.keys.Undo)
	return m.run(t.ID, effMove, "restoring", func(ctx context.Context) actionMsg {
		var done []string
		undo := &undoEntry{desc: "restore " + quote(t), run: func(ctx context.Context) error {
			var errs []error
			for i := len(done) - 1; i >= 0; i-- {
				errs = append(errs, st.API.DeleteTask(ctx, done[i]))
			}
			return errors.Join(errs...)
		}}
		for _, id := range ids {
			if _, err := st.API.UpdateTask(ctx, id, map[string]any{"deleted_at": nil}); err != nil {
				if len(done) == 0 {
					return actionMsg{err: fmt.Errorf("restore %s: %w", quote(t), err)}
				}
				return actionMsg{err: fmt.Errorf("restore %s: %w (%s undoes it)", quote(t), err, undoKey), keepUndo: undo}
			}
			done = append(done, id)
		}
		ok := "Restored " + quote(t)
		if n := len(ids) - 1; n > 0 {
			ok += " and " + plural(n, "subtask")
		}
		return actionMsg{ok: ok, undo: undo}
	})
}

// trashedWith is the subtasks of t, at every depth, that went to the Trash
// with it: within a minute of it, as deleting a task with its subtasks does.
func trashedWith(trash []api.Task, t api.Task) []api.Task {
	if t.DeletedAt == nil {
		return nil
	}
	children := map[string][]api.Task{}
	for _, x := range trash {
		if x.ParentID != nil && x.DeletedAt != nil {
			children[*x.ParentID] = append(children[*x.ParentID], x)
		}
	}
	var out []api.Task
	var walk func(id string)
	walk = func(id string) {
		for _, c := range children[id] {
			if d := *c.DeletedAt - *t.DeletedAt; d >= -60_000 && d <= 60_000 {
				out = append(out, c)
				walk(c.ID)
			}
		}
	}
	walk(t.ID)
	return out
}
