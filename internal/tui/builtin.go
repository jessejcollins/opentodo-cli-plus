package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/filter"
)

// Built-in views: g V lists views that otclip brings itself. They open like
// the saved views, but exist only here: nothing is saved in OpenTodo.

// builtInView is one of them.
type builtInView struct {
	id, name string
	// query is in OpenTodo's filter language, as a saved view's is.
	query string
	// also is what the query can't say, or nil.
	also func(m *Model, t api.Task) bool
	// byProject groups the tasks by project instead of by day.
	byProject bool
}

// builtInViews is all of them, in the order g V lists them. None lists
// subtasks.
var builtInViews = []builtInView{
	{id: "p1", name: "Priority 1", query: "p1 & !subtask"},
	{id: "p2", name: "Priority 2", query: "p2 & !subtask"},
	{id: "p3", name: "Priority 3", query: "p3 & !subtask"},
	{id: "p4", name: "Priority 4 (no priority)", query: "p4 & !subtask"},
	{id: "deep", name: "Energy: deep", query: "energy: deep & !subtask"},
	{id: "medium", name: "Energy: medium", query: "energy: medium & !subtask"},
	{id: "low", name: "Energy: low", query: "energy: low & !subtask"},
	{id: "minimal", name: "Energy: minimal", query: "energy: minimal & !subtask"},
	{id: "noenergy", name: "No energy", query: "no energy & !subtask"},
	{id: "nodate", name: "No due date", query: "no date & !subtask", byProject: true},
	// OpenTodo's filter language has no word for it.
	{id: "noestimate", name: "No estimate", query: "!subtask",
		also: func(_ *Model, t api.Task) bool { return t.Estimate == nil || *t.Estimate <= 0 }},
	{id: "repeating", name: "Repeating", query: "recurring & !subtask"},
	{id: "once", name: "Not repeating", query: "!recurring & !subtask"},
	{id: "reopen", name: "Subtasks reopen on repeat", query: "recurring & !subtask",
		also: func(m *Model, t api.Task) bool { return m.progress[t.ID].Total > 0 && reopensSubtasks(t) }},
	// Not a habit: it can't have the setting, so it isn't off either.
	{id: "staydone", name: "Subtasks stay done on repeat", query: "recurring & !subtask & !habit",
		also: func(m *Model, t api.Task) bool { return m.progress[t.ID].Total > 0 && !t.ReopenSubtasks }},
}

// builtInByID is the built-in view of the place id.
func builtInByID(id string) (builtInView, bool) {
	id, ok := strings.CutPrefix(id, placeBuiltIn)
	if !ok {
		return builtInView{}, false
	}
	i := slices.IndexFunc(builtInViews, func(v builtInView) bool { return v.id == id })
	if i < 0 {
		return builtInView{}, false
	}
	return builtInViews[i], true
}

// builtInTasks is the open tasks of v.
func (m Model) builtInTasks(v builtInView, tasks []api.Task, env *filter.Env) []api.Task {
	q, err := filter.Parse(v.query)
	if err != nil {
		return nil // a test reads every query
	}
	mt := q.Bind(env)
	var in []api.Task
	for _, t := range tasks {
		if mt.Match(t, false) && (v.also == nil || v.also(&m, t)) {
			in = append(in, t)
		}
	}
	return in
}

// evalBuiltIn lists v from tasks.
func (m Model) evalBuiltIn(v builtInView, tasks []api.Task) []agenda.Group {
	in := m.builtInTasks(v, tasks, m.filterEnv())
	if v.byProject {
		return agenda.ByProject(in, m.snap.Projects, agenda.UndatedKey)
	}
	return agenda.ByDay(in, m.today(), agenda.BuiltInKey)
}

// openBuiltInPicker lists the built-in views to choose from, each with its
// number of open tasks.
func (m *Model) openBuiltInPicker() tea.Cmd {
	if m.snap == nil {
		return nil
	}
	tasks, env := agenda.WithoutKept(m.snap.Tasks), m.filterEnv()
	m.picks, m.pickSel, m.pickKind = nil, 0, pickBuiltIn
	for i, v := range builtInViews {
		p := pick{id: placeBuiltIn + v.id, name: v.name, count: len(m.builtInTasks(v, tasks, env))}
		m.picks = append(m.picks, p)
		if m.viewOn && p.id == m.viewID {
			m.pickSel = i
		}
	}
	return m.startInput(modePickView, "", "type to filter")
}
