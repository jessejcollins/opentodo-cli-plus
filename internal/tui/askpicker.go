package tui

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
)

// The settings' lists of models and efforts to ask Claude with. The first
// choice is Claude Code's own default, kept as an empty setting. A model's
// full name can be typed as well.

const ownDefault = "default"

// askChoice is a model or an effort as its row in the settings shows it.
func askChoice(id string) string {
	if id == "" {
		return ownDefault + sDim.Render("  Claude Code's own")
	}
	return id
}

// askChoices is what the open list offers, and what is chosen now.
func (m Model) askChoices() (choices []assist.Choice, current string) {
	choices, current = []assist.Choice{{Note: "Claude Code's own"}}, m.ask.model
	if m.mode == modePickEffort {
		current = m.ask.effort
	}
	if m.opt.Assistant != nil {
		if m.mode == modePickEffort {
			choices = append(choices, m.opt.Assistant.Efforts()...)
		} else {
			choices = append(choices, m.opt.Assistant.Models()...)
		}
	}
	if !slices.ContainsFunc(choices, func(c assist.Choice) bool { return c.ID == current }) {
		choices = append(choices, assist.Choice{ID: current})
	}
	typed := strings.TrimSpace(m.input.Value())
	if typed == "" {
		return choices, current
	}
	exact := false
	choices = slices.DeleteFunc(choices, func(c assist.Choice) bool {
		name := c.ID
		if name == "" {
			name = ownDefault
		}
		exact = exact || strings.EqualFold(name, typed)
		return !strings.Contains(strings.ToLower(name), strings.ToLower(typed))
	})
	if m.mode == modePickModel && !exact && modelName(typed) {
		choices = append(choices, assist.Choice{ID: typed, Note: "the model with this name"})
	}
	return choices, current
}

// modelName reports whether s can be a model's name: one word, which the
// command can't take for an option.
func modelName(s string) bool {
	return !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
}

func (m *Model) openAskPicker(md mode) tea.Cmd {
	cmd := m.startInput(md, "", "")
	choices, current := m.askChoices()
	m.pickSel = slices.IndexFunc(choices, func(c assist.Choice) bool { return c.ID == current })
	return cmd
}

func (m Model) updateAskPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	choices, _ := m.askChoices()
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		return m, m.openSettings()
	case "enter":
		if len(choices) == 0 {
			return m, nil
		}
		name, setting, id := "model", "assistant_model", choices[min(m.pickSel, len(choices)-1)].ID
		if m.mode == modePickEffort {
			name, setting = "effort", "assistant_effort"
			m.ask.effort = id
		} else {
			m.ask.model = id
		}
		m.endInput()
		m.openSettings() // which shows the choice
		if m.opt.SaveSetting == nil {
			return m, nil // the demo: until otclip quits
		}
		if err := m.opt.SaveSetting(setting, id); err != nil {
			return m, m.flash("The "+name+" is changed, but it couldn't be saved: "+err.Error(), true)
		}
		return m, nil
	case "up", "ctrl+p", "shift+tab":
		m.pickSel = max(min(m.pickSel, len(choices)-1)-1, 0)
	case "down", "ctrl+n", "tab":
		m.pickSel = min(m.pickSel+1, max(len(choices)-1, 0))
	default:
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.pickSel = 0
		}
		m.ensureVisible()
		return m, cmd
	}
	return m, nil
}

func (m Model) renderAskPicker(w int) string {
	title, none := "Claude model  ", "   no model has this name"
	if m.mode == modePickEffort {
		title, none = "Claude effort  ", "   no effort matches"
	}
	lines := []string{sPrompt.Render(title) + m.input.View()}
	choices, current := m.askChoices()
	if len(choices) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render(none)), "\n")
	}
	sel := min(m.pickSel, len(choices)-1)
	for i, c := range choices {
		check, marker, name := "  ", "   ", c.ID
		if name == "" {
			name = ownDefault
		}
		if c.ID == current {
			check = sOK.Render("✓ ")
		}
		if i == sel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(name)
		}
		row := marker + check + name
		if c.Note != "" {
			row += sDim.Render("  " + c.Note)
		}
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 72))[0]
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}
