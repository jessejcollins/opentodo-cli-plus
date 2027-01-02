package tui

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Energy: Y (or ~) sets how much energy a task asks for, as OpenTodo's Energy
// levels do: deep, medium, low, minimal or none. Minimal is the level below
// Low that OpenTodo lets you name yourself (since v1.34). The name is in your
// settings there, encrypted, so otclip calls it minimal, as OpenTodo's filters
// do.

// energyLevels is the choices of the picker, in its order. key picks one
// without moving to it.
var energyLevels = []struct{ value, name, key string }{
	{"deep", "Deep", "d"},
	{"medium", "Medium", "m"},
	{"low", "Low", "l"},
	{"minimal", "Minimal", "i"}, // m and n are taken
	{"", "None", "n"},
}

// energyOf is the energy t asks for: deep, medium, low, minimal or "".
func energyOf(t api.Task) string {
	if t.Energy == nil {
		return ""
	}
	switch e := strings.ToLower(*t.Energy); e {
	case "deep", "medium", "low", "minimal":
		return e
	}
	return ""
}

// energyMark is a task's energy as its row shows it, such as "↯ deep".
func energyMark(level string) string {
	return lipgloss.NewStyle().Foreground(energyColor(level)).Render("↯ " + level)
}

// energyColor is the color of a level: red for deep, as P1 has, yellow for
// medium, green for low, and dim for minimal.
func energyColor(level string) color.Color {
	switch level {
	case "deep":
		return cRed
	case "medium":
		return cYellow
	case "minimal":
		return cDim
	}
	return cGreen
}

// energyOfAll is the level every task of ts has, or false when they differ.
func energyOfAll(ts []api.Task) (string, bool) {
	level := energyOf(ts[0])
	return level, !slices.ContainsFunc(ts, func(t api.Task) bool { return energyOf(t) != level })
}

// setEnergyAll gives every task of ts the energy level ("" for none).
func (m *Model) setEnergyAll(ts []api.Task, level string) tea.Cmd {
	done := "Energy of %s: " + level
	if level == "" {
		done = "No energy level for %s"
	}
	return m.forEach(ts, done, "energy of", func(t api.Task) tea.Cmd { return m.setEnergy(t, level) })
}

// openEnergy offers the levels for ts, on the one they have.
func (m *Model) openEnergy(ts []api.Task) tea.Cmd {
	m.setTargets(ts)
	m.pickSel = len(energyLevels) - 1
	current, same := energyOfAll(ts)
	for i, l := range energyLevels {
		if same && l.value == current {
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
		ts, level := m.targets, energyLevels[m.pickSel].value
		m.endInput()
		return m, m.setEnergyAll(ts, level)
	default:
		for _, l := range energyLevels {
			if k == l.key {
				ts := m.targets
				m.endInput()
				return m, m.setEnergyAll(ts, l.value)
			}
		}
		if key.Matches(msg, m.keys.Energy) { // the key that opened it
			m.endInput()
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
	lines := []string{sPrompt.Render("↯ Energy of " + m.targetName())}
	current, same := energyOfAll(m.targets)
	for i, l := range energyLevels {
		check := "  "
		if same && l.value == current {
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
