package tui

import (
	"context"
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Energy: Y (or ~) sets how much energy a task asks for, as OpenTodo's Energy
// levels do: deep, medium, low or none.

// energyLevels is the choices of the picker, in its order. key picks one
// without moving to it.
var energyLevels = []struct{ value, name, key string }{
	{"deep", "Deep", "d"},
	{"medium", "Medium", "m"},
	{"low", "Low", "l"},
	{"", "None", "n"},
}

// energyOf is the energy t asks for: deep, medium, low or "".
func energyOf(t api.Task) string {
	if t.Energy == nil {
		return ""
	}
	switch e := strings.ToLower(*t.Energy); e {
	case "deep", "medium", "low":
		return e
	}
	return ""
}

// energyMark is a task's energy as its row shows it, such as "↯ deep".
func energyMark(level string) string {
	return lipgloss.NewStyle().Foreground(energyColor(level)).Render("↯ " + level)
}

// energyColor is the color of a level: red for deep, as P1 has, yellow for
// medium, green for low.
func energyColor(level string) color.Color {
	switch level {
	case "deep":
		return cRed
	case "medium":
		return cYellow
	}
	return cGreen
}

// openEnergy offers the levels for t, on the one it has.
func (m *Model) openEnergy(t api.Task) tea.Cmd {
	m.target, m.pickSel = t, len(energyLevels)-1
	for i, l := range energyLevels {
		if l.value == energyOf(t) {
			m.pickSel = i
		}
	}
	m.mode = modePickEnergy
	m.ensureVisible()
	return nil
}

// updateEnergy handles the picker's keys: ↑ ↓ and enter, or a level's letter.
func (m Model) updateEnergy(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k := msg.String(); k {
	case "esc", "ctrl+c", "q", "Y", "~":
		m.endInput()
		return m, nil
	case "up", "k", "ctrl+p", "shift+tab":
		m.pickSel = max(m.pickSel-1, 0)
		return m, nil
	case "down", "j", "ctrl+n", "tab":
		m.pickSel = min(m.pickSel+1, len(energyLevels)-1)
		return m, nil
	case "enter", "space":
		t, level := m.target, energyLevels[m.pickSel].value
		m.endInput()
		return m, m.setEnergy(t, level)
	default:
		for _, l := range energyLevels {
			if k == l.key {
				t := m.target
				m.endInput()
				return m, m.setEnergy(t, l.value)
			}
		}
	}
	return m, nil
}

// setEnergy gives t the energy level ("" for none); undo puts the old one back.
func (m *Model) setEnergy(t api.Task, level string) tea.Cmd {
	old := energyOf(t)
	if level == old {
		if level == "" {
			return m.flash(quote(t)+" has no energy level", false)
		}
		return m.flash(quote(t)+" is already "+level+" energy", false)
	}
	// null clears it, as the API documents.
	value := func(level string) any {
		if level == "" {
			return nil
		}
		return level
	}
	st, pending, ok := m.st, "↯ "+level, "Energy of "+quote(t)+": "+level
	if level == "" {
		pending, ok = "↯ none", "No energy level for "+quote(t)
	}
	return m.run(t.ID, effEdit, pending, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"energy": value(level)}); err != nil {
			return actionMsg{err: fmt.Errorf("set energy: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "energy of " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"energy": value(old)})
			return err
		}}}
	})
}

// renderEnergyPicker is the picker's part of the footer.
func (m Model) renderEnergyPicker(w int) string {
	lines := []string{sPrompt.Render("↯ Energy of " + quote(m.target))}
	current := energyOf(m.target)
	for i, l := range energyLevels {
		check := "  "
		if l.value == current {
			check = sOK.Render("✓ ")
		}
		name := l.name
		if l.value == "" {
			name = sDim.Render(l.name)
		}
		marker := "   "
		if i == m.pickSel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(l.name)
		}
		row := marker + check + keycap(l.key) + " " + name
		if i == m.pickSel {
			row = m.highlight([]string{row}, true, min(w, 40))[0]
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}
