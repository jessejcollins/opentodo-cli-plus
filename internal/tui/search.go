package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

// openSearch starts typing a search, or edits the one shown.
func (m *Model) openSearch() tea.Cmd {
	if !m.searchOn {
		m.searchOn, m.query, m.searchPrev = true, "", m.selID
		m.rebuild()
	}
	return m.startInput(modeSearch, m.query, "part of a task's name, @label or #project")
}

// updateSearch handles keys while typing a search: the list follows the
// text, ↑ ↓ choose a result, enter keeps the results to act on, esc goes back.
func (m Model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		m.closeSearch(false)
		return m, nil
	case "enter":
		m.endInput()
		if len(m.searchResults()) == 0 {
			m.closeSearch(false)
		}
		return m, nil
	case "up", "ctrl+p", "shift+tab":
		m.moveCursor(-1)
		return m, nil
	case "down", "ctrl+n", "tab":
		m.moveCursor(1)
		return m, nil
	}
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if v := m.input.Value(); v != before {
		m.query = v
		m.selID = ""
		m.rebuild()
		m.cursor = -1
		m.moveCursor(1) // the best match
	}
	return m, cmd
}

// searchResults is the tasks listed by the search.
func (m Model) searchResults() []line {
	var out []line
	for _, l := range m.lines {
		if l.kind == lineTask && l.group == agenda.SearchKey {
			out = append(out, l)
		}
	}
	return out
}

// closeSearch goes back to the list the search began in. With jump, it goes
// to the selected result: in that list if it's there, else in the next one
// that has it. Otherwise, or when it's in none, the selection goes back to
// where it was before the search.
func (m *Model) closeSearch(jump bool) {
	sel, began := m.selID, m.view
	m.searchOn, m.query = false, ""
	if jump && sel != "" {
		for i := viewKind(0); i < numViews; i++ {
			m.view, m.selID = (began+i)%numViews, sel
			m.rebuild()
			if t, ok := m.selected(); ok && t.ID == sel {
				return
			}
		}
		m.view = began
	}
	m.selID = m.searchPrev
	m.top = 0
	m.rebuild()
}
