package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// pick is one choice in a picker. In the project picker an empty id is the
// Inbox. In the label picker, on marks a label the task has and create the
// choice that makes a new label of the typed name. In the view picker, on
// marks a pinned view, count is the open tasks it lists and broken a view
// whose query otclip can't show.
type pick struct {
	id, name   string
	position   float64
	on, create bool
	count      int
	broken     bool
}

const pickerRows = 7

// projectPicks lists the Inbox and every open project, in OpenTodo's order.
func (m Model) projectPicks() []pick {
	out := []pick{{id: "", name: "Inbox", position: -1}}
	if m.snap == nil {
		return out
	}
	for _, p := range m.snap.Projects {
		if !p.Archived {
			out = append(out, pick{id: p.ID, name: p.Name, position: p.Position})
		}
	}
	slices.SortStableFunc(out[1:], func(a, b pick) int {
		return cmp.Or(cmp.Compare(a.position, b.position), cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)))
	})
	return out
}

// filteredPicks narrows the picker to the typed text: names that start with
// it first, then names that contain it.
func (m Model) filteredPicks() []pick {
	q := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(m.input.Value(), "#")))
	if q == "" {
		return m.picks
	}
	var prefix, contains []pick
	for _, p := range m.picks {
		name := strings.ToLower(p.name)
		switch {
		case strings.HasPrefix(name, q):
			prefix = append(prefix, p)
		case strings.Contains(name, q):
			contains = append(contains, p)
		}
	}
	return append(prefix, contains...)
}

// updatePicker handles the picker's own keys; others go to the filter input.
func (m Model) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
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
		t := m.target
		m.endInput()
		if len(picks) == 0 {
			return m, m.flash("No project matches", false), true
		}
		return m, m.moveProject(t, picks[min(m.pickSel, len(picks)-1)]), true
	}
	return m, nil, false
}

func currentProject(t api.Task) string {
	if t.ProjectID == nil {
		return ""
	}
	return *t.ProjectID
}

func (m *Model) moveProject(t api.Task, p pick) tea.Cmd {
	label := "#" + p.name
	if p.id == "" {
		label = "Inbox"
	}
	if currentProject(t) == p.id {
		return m.flash(quote(t)+" is already in "+label, false)
	}
	st, snap := m.st, m.snap
	return m.run(t.ID, effMove, label, func(ctx context.Context) actionMsg {
		res, err := st.MoveToProject(ctx, snap, t, p.id)
		if err != nil && res == nil {
			return actionMsg{err: fmt.Errorf("move %s to %s: %w", quote(t), label, err)}
		}
		msg := actionMsg{undo: &undoEntry{desc: "move " + quote(t) + " to " + label, run: res.Undo}}
		if err != nil {
			msg.err = err
			return msg
		}
		msg.ok = "Moved " + quote(t) + " to " + label
		if res.Subtasks > 0 {
			msg.ok += " with " + plural(res.Subtasks, "subtask")
		}
		if res.Detached {
			msg.ok += " (no longer a subtask)"
		}
		return msg
	})
}

// renderPicker is the picker's part of the footer: the filter and the list.
func (m Model) renderPicker(w int) string {
	picks := m.filteredPicks()
	lines := []string{sPrompt.Render("→ Move "+quote(m.target)+" to project  ") + m.input.View()}
	if len(picks) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render("   no project matches")), "\n")
	}
	sel := min(m.pickSel, len(picks)-1)
	start := max(0, min(sel-pickerRows/2, len(picks)-pickerRows))
	end := min(len(picks), start+pickerRows)
	current := currentProject(m.target)
	for i := start; i < end; i++ {
		p := picks[i]
		name, st := "#"+p.name, sProject
		if p.id == "" {
			name, st = "Inbox", sDim
		}
		marker := "   "
		if i == sel {
			marker, st = sBar.Render(" ┃ "), st.Bold(true)
		}
		row := marker + st.Render(name)
		if p.id == current {
			row += sDim.Render("  current")
		}
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 40))[0]
		}
		lines = append(lines, row)
	}
	if more := len(picks) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	return strings.Join(lines, "\n")
}
