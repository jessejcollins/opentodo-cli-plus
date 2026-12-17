package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/filter"
)

// Saved views: g v lists the views made in OpenTodo, and enter shows one in
// place of the list, grouped and ordered as the view asks. otclip only reads
// views; it never creates or changes one.

// viewResult is a saved view worked out against the snapshot.
type viewResult struct {
	groups []agenda.Group
	// notes say why nothing is listed (broken), or name what the query
	// uses that the account doesn't have.
	notes  []string
	broken bool
	open   int // the open tasks it matches: the view's count
	// empty is what to say when it lists nothing; "" says no task matches.
	empty string
}

// filterEnv is what a view's query is matched in.
func (m Model) filterEnv() *filter.Env {
	env := &filter.Env{Now: m.today(), WeekStart: m.opt.WeekStart, Labels: m.snap.Labels, Projects: m.snap.Projects,
		Sections: m.snap.Sections, Tasks: m.byID}
	if m.st != nil && m.st.Me != nil {
		u := m.st.Me.User
		env.MeID, env.MeNames = u.ID, []string{u.Name, u.Email}
	}
	return env
}

// evalView matches v's query against tasks. A query that doesn't parse, or
// that uses something otclip can't work out, lists nothing and says why: a
// view never shows results that differ from OpenTodo's.
func (m Model) evalView(v api.View, tasks []api.Task, env *filter.Env) viewResult {
	if isPlace(v.ID) {
		return m.evalPlace(v.ID, tasks)
	}
	q, err := filter.Parse(v.Query)
	if err != nil {
		return viewResult{broken: true, notes: []string{"This view’s query can’t be read: " + err.Error(), "Its query is: " + v.Query}}
	}
	if un := q.Unsupported(); len(un) > 0 {
		return viewResult{broken: true, notes: []string{
			"otclip can’t show this view: its query uses " + strings.Join(un, ", ") + ".", "Its query is: " + v.Query}}
	}
	mt := q.Bind(env)
	if len(mt.Unsupported) > 0 {
		return viewResult{broken: true, notes: []string{
			"otclip can’t show this view: its query uses " + strings.Join(mt.Unsupported, ", ") + ".", "Its query is: " + v.Query}}
	}
	var matched []api.Task
	open := 0
	for _, t := range tasks {
		if mt.Match(t, v.ShowCompleted) {
			matched = append(matched, t)
			if t.CompletedAt == nil {
				open++
			}
		}
	}
	// Completed tasks the view only shows as well go to their own group;
	// when the query asks for them, they are the results.
	splitDone := v.ShowCompleted && !q.NamesState()
	return viewResult{
		groups: agenda.ViewGroups(matched, v, m.snap.Projects, m.snap.Labels, env.Now, splitDone),
		notes:  mt.Warnings,
		open:   open,
	}
}

// currentView is the view shown, if it still exists.
func (m Model) currentView() (api.View, bool) {
	if !m.viewOn || m.snap == nil {
		return api.View{}, false
	}
	if isPlace(m.viewID) {
		return m.placeView(m.viewID)
	}
	for _, v := range m.snap.Views {
		if v.ID == m.viewID {
			return v, true
		}
	}
	return api.View{}, false
}

// listViews is the saved views otclip can show: the lists, not the dashboards.
func listViews(views []api.View) []api.View {
	var out []api.View
	for _, v := range views {
		if v.Kind == "" || v.Kind == "list" {
			out = append(out, v)
		}
	}
	return out
}

// openViewPicker lists the saved views to choose from.
func (m *Model) openViewPicker() tea.Cmd {
	if m.snap == nil {
		return nil
	}
	views := listViews(m.snap.Views)
	switch {
	case m.snap.ViewsErr != nil:
		return m.flash("Couldn't load your saved views: "+m.snap.ViewsErr.Error(), true)
	case len(views) == 0 && len(m.snap.Views) > 0:
		return m.flash("Your saved views are all dashboards, which otclip doesn't show", false)
	case len(views) == 0:
		return m.flash("No saved views yet. Save one in OpenTodo and it shows up here.", false)
	}
	tasks, env := agenda.WithoutKept(m.snap.Tasks), m.filterEnv()
	m.picks, m.pickSel, m.pickKind = m.picks[:0], 0, ""
	for i, v := range views {
		res := m.evalView(v, tasks, env)
		m.picks = append(m.picks, pick{id: v.ID, name: v.Name, on: v.Pinned, count: res.open, broken: res.broken})
		if m.viewOn && v.ID == m.viewID {
			m.pickSel = i
		}
	}
	return m.startInput(modePickView, "", "type to filter")
}

// updateViewPicker handles the picker's own keys; others go to the filter.
func (m Model) updateViewPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	picks := m.filteredPicks()
	switch msg.String() {
	case "up", "ctrl+p", "shift+tab":
		if m.pickSel > 0 {
			m.pickSel--
		}
		return m, nil, true
	case "down", "ctrl+n", "tab":
		if m.pickSel < len(picks)-1 {
			m.pickSel++
		}
		return m, nil, true
	case "enter":
		m.endInput()
		if len(picks) == 0 {
			return m, m.flash("Nothing matches", false), true
		}
		id := picks[min(m.pickSel, len(picks)-1)].id
		if isPlace(id) {
			return m, m.openPlace(id), true
		}
		m.openView(id)
		return m, nil, true
	}
	return m, nil, false
}

// openView shows the saved view id in place of the list.
func (m *Model) openView(id string) {
	if !m.viewOn {
		m.viewPrev = m.selID
		if m.searchOn { // go back to where the search began, not to a result
			m.viewPrev = m.searchPrev
		}
	}
	m.searchOn, m.query = false, ""
	m.sub = nil
	m.viewOn, m.viewID = true, id
	m.details = false
	m.selID = ""
	m.top, m.cursor = 0, 0
	m.rebuild()
}

// closeView goes back to Today or Upcoming, to the task selected before the
// view was opened.
func (m *Model) closeView() {
	if !m.viewOn {
		return
	}
	m.viewOn, m.viewID = false, ""
	m.selID = m.viewPrev
	m.top = 0
	m.rebuild()
}

// viewKeys is the keys of the groups t would be listed in in the view shown.
func (m *Model) viewKeys(t api.Task) []string {
	v, ok := m.currentView()
	if !ok {
		return nil
	}
	var keys []string
	if isByDayPlace(v.ID) {
		// A subtask with no date goes by its parent's, so t's group takes
		// the whole list to work out.
		tasks := slices.Clone(agenda.WithoutKept(m.snap.Tasks))
		same := func(x api.Task) bool { return x.ID == t.ID }
		if i := slices.IndexFunc(tasks, same); i >= 0 {
			tasks[i] = t
		}
		for _, g := range m.evalPlace(v.ID, tasks).groups {
			if slices.ContainsFunc(g.Tasks, same) {
				keys = append(keys, g.Key)
			}
		}
		return keys
	}
	for _, g := range m.evalView(v, []api.Task{t}, m.filterEnv()).groups {
		keys = append(keys, g.Key)
	}
	return keys
}

// renderViewPicker is the picker's part of the footer: the filter and the
// views, each with the number of open tasks it lists.
func (m Model) renderViewPicker(w int) string {
	picks := m.filteredPicks()
	title, none := "▤ Open view  ", "no view matches"
	switch m.pickKind {
	case pickLabels:
		title, none = "@ Labels  ", "no label matches"
	case pickBuiltIn:
		title = "▤ Built-in views  "
	case pickProjects:
		title, none = "# Projects  ", "no project matches"
	}
	lines := []string{sPrompt.Render(title) + m.input.View()}
	if len(picks) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render("   "+none)), "\n")
	}
	sel := min(m.pickSel, len(picks)-1)
	start := max(0, min(sel-pickerRows/2, len(picks)-pickerRows))
	end := min(len(picks), start+pickerRows)
	for i := start; i < end; i++ {
		p := picks[i]
		marker, st := "   ", sProject
		if i == sel {
			marker, st = sBar.Render(" ┃ "), st.Bold(true)
		}
		row := marker + st.Render(p.name)
		switch {
		case p.broken:
			row += sDim.Render("  can’t be shown here")
		default:
			row += "  " + sCount.Render(fmt.Sprint(p.count))
		}
		if p.on {
			row += sDim.Render("  ★")
		}
		if m.viewOn && p.id == m.viewID {
			row += sDim.Render("  open")
		}
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 48))[0]
		}
		lines = append(lines, row)
	}
	if more := len(picks) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	return strings.Join(lines, "\n")
}
