package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The settings screen: , lists the settings, enter changes the one selected.
// A change applies at once and is kept in the config file.

// setting is one row of the settings screen.
type setting struct {
	name  string
	value func(m Model) string   // what it is set to, as the row shows it
	open  func(m *Model) tea.Cmd // enter: change it
}

// settingRows is the rows of the settings screen, in order.
func settingRows() []setting {
	return []setting{
		{
			name: "Theme",
			value: func(m Model) string {
				t, _ := themeByID(m.themeID)
				return t.Name + sDim.Render("  "+themeNote(t))
			},
			open: func(m *Model) tea.Cmd { return m.openThemePicker() },
		},
		{
			name: "Accessibility",
			value: func(m Model) string {
				on := "off"
				if m.accessible {
					on = "on"
				}
				return on + sDim.Render("  priorities as p1 to p4, not only by color")
			},
			open: func(m *Model) tea.Cmd { return m.toggleAccessible() },
		},
		{
			name: "Shortcuts",
			value: func(m Model) string {
				if len(m.custom) == 0 {
					return "otclip's own" + sDim.Render("  choose other keys")
				}
				return fmt.Sprintf("%d changed", len(m.custom))
			},
			open: func(m *Model) tea.Cmd { return m.openShortcuts() },
		},
		{
			name:  "Focus timer",
			value: func(m Model) string { return m.timerSummary() },
			open:  func(m *Model) tea.Cmd { return m.openTimerSettings() },
		},
		{
			name: "Self-update",
			value: func(m Model) string {
				v := "on" + sDim.Render("  offer to install a new release")
				if !m.selfUpdate {
					v = "off" + sDim.Render("  only say a new release is out")
				}
				if m.opt.CheckUpdate != nil && !m.opt.OfferUpdate {
					v += sDim.Render(" · this otclip can't replace itself")
				}
				return v
			},
			open: func(m *Model) tea.Cmd { return m.toggleSelfUpdate() },
		},
		{
			name: "Ask Claude",
			value: func(m Model) string {
				if m.ask.on {
					return "on" + sDim.Render("  "+keyName(m.keys.Ask)+" sends it your open tasks")
				}
				return "off"
			},
			open: func(m *Model) tea.Cmd {
				if m.ask.on {
					return m.setAsk(false)
				}
				return m.openAsk() // which asks first
			},
		},
		{
			name:  "Claude model",
			value: func(m Model) string { return askChoice(m.ask.model) },
			open:  func(m *Model) tea.Cmd { return m.openAskPicker(modePickModel) },
		},
		{
			name:  "Claude effort",
			value: func(m Model) string { return askChoice(m.ask.effort) },
			open:  func(m *Model) tea.Cmd { return m.openAskPicker(modePickEffort) },
		},
	}
}

// themeNote says what kind of theme t is and whose palette.
func themeNote(t Theme) string {
	if t.By == "" {
		return t.kind()
	}
	return t.kind() + " · palette by " + t.By
}

// setTheme draws everything with t from now on. It doesn't save the choice.
func (m *Model) setTheme(t Theme) {
	applyTheme(t)
	if m.themeID == "" {
		m.themeID = t.ID
	}
	m.spin.Style = lipgloss.NewStyle().Foreground(cMagenta)

	// The inputs: quiet placeholders, and on a painted theme a cursor in
	// the theme's accent instead of the terminal's white.
	in := textinput.DefaultDarkStyles()
	in.Focused.Placeholder, in.Blurred.Placeholder = sDim, sDim
	notes := textarea.DefaultDarkStyles()
	notes.Focused.CursorLine = lipgloss.NewStyle() // no band across the cursor's line
	notes.Focused.Placeholder, notes.Blurred.Placeholder = sDim, sDim
	if t.painted() {
		text := lipgloss.NewStyle().Foreground(t.Fg)
		in.Focused.Text, in.Blurred.Text = text, text
		in.Cursor.Color = t.Accent
		notes.Focused.Text, notes.Blurred.Text = text, text
		notes.Focused.Base, notes.Blurred.Base = lipgloss.NewStyle(), lipgloss.NewStyle()
		notes.Focused.EndOfBuffer, notes.Blurred.EndOfBuffer = sDim, sDim
		notes.Focused.Prompt, notes.Blurred.Prompt = sDim, sDim
		notes.Blurred.CursorLine = lipgloss.NewStyle()
		notes.Cursor.Color = t.Accent
	}
	m.input.SetStyles(in)
	m.notes.SetStyles(notes)
}

// openSettings shows the settings screen.
func (m *Model) openSettings() tea.Cmd {
	m.mode = modeSettings
	m.settingSel = min(m.settingSel, len(settingRows())-1)
	m.ensureVisible()
	return nil
}

func (m Model) updateSettings(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c", "q", ",":
		m.endInput()
		m.askUpdate() // turned on in here
		return m, nil
	case "up", "k", "ctrl+p", "shift+tab":
		m.settingSel = max(m.settingSel-1, 0)
	case "down", "j", "ctrl+n", "tab":
		m.settingSel = min(m.settingSel+1, len(settingRows())-1)
	case "enter", "space", "right", "l":
		return m, settingRows()[m.settingSel].open(&m)
	default:
		if key.Matches(msg, m.keys.Settings) { // the key that opened them
			m.endInput()
			m.askUpdate()
		}
	}
	return m, nil
}

// toggleAccessible turns the accessibility setting on or off and keeps it in
// the config file. The settings stay open over the list, which shows it.
func (m *Model) toggleAccessible() tea.Cmd {
	m.accessible = !m.accessible
	m.ensureVisible()
	if m.opt.SaveSetting == nil {
		return nil // the demo: until otclip quits
	}
	if err := m.opt.SaveSetting("accessibility", m.accessible); err != nil {
		m.endInput() // to say so
		return m.flash("Accessibility is changed, but it couldn't be saved: "+err.Error(), true)
	}
	return nil
}

// toggleSelfUpdate turns the Self-update setting on or off and keeps it in
// the config file. Turned on with a newer release out and not yet offered,
// the offer comes once the settings close (and any message has cleared); turned off, an offer that was
// waiting is dropped.
func (m *Model) toggleSelfUpdate() tea.Cmd {
	m.selfUpdate = !m.selfUpdate
	m.offerUpdate = m.selfUpdate && m.newVersion != "" && m.opt.OfferUpdate && !m.updateAsked
	if m.opt.SaveSetting == nil {
		return nil // the demo: until otclip quits
	}
	if err := m.opt.SaveSetting("self_update", m.selfUpdate); err != nil {
		m.endInput() // to say so
		return m.flash("Self-update is changed, but it couldn't be saved: "+err.Error(), true)
	}
	return nil
}

// renderSettings is the settings screen's part of the footer.
func (m Model) renderSettings(w int) string {
	lines := []string{sPrompt.Render("Settings")}
	settings, nameW := settingRows(), 0
	for _, s := range settings {
		nameW = max(nameW, lipgloss.Width(s.name))
	}
	for i, s := range settings {
		marker, name := "   ", sDim.Render(s.name)
		if i == m.settingSel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(s.name)
		}
		row := marker + name + strings.Repeat(" ", nameW-lipgloss.Width(s.name)+3) + s.value(m)
		if i == m.settingSel {
			row = m.highlight([]string{row}, true, min(w, 72))[0]
		}
		lines = append(lines, row)
	}
	if m.status != "" && m.statusErr { // why a setting couldn't change, or be saved
		lines = append(lines, sErr.Render("✗  ")+m.status)
	}
	return strings.Join(lines, "\n")
}

// openThemePicker lists the themes, on the one in use. Moving through the
// list tries each theme on the whole screen.
func (m *Model) openThemePicker() tea.Cmd {
	m.themeBefore = theme.ID
	m.picks, m.pickSel = m.picks[:0], 0
	for i, t := range themes {
		m.picks = append(m.picks, pick{id: t.ID, name: t.Name, on: t.ID == m.themeID})
		if t.ID == m.themeID {
			m.pickSel = i
		}
	}
	return m.startInput(modePickTheme, "", "type to filter")
}

func (m Model) updateThemePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	picks := m.filteredPicks()
	switch msg.String() {
	case "esc", "ctrl+c":
		// Back to the settings, with the theme as it was.
		before, _ := themeByID(m.themeBefore)
		m.setTheme(before)
		m.endInput()
		m.openSettings()
		return m, askBackground()
	case "enter":
		m.endInput()
		if len(picks) == 0 {
			before, _ := themeByID(m.themeBefore)
			m.setTheme(before)
			return m, tea.Batch(m.flash("No theme matches", false), askBackground())
		}
		return m, tea.Batch(m.chooseTheme(picks[min(m.pickSel, len(picks)-1)].id), askBackground())
	case "up", "ctrl+p", "shift+tab":
		m.pickSel = max(min(m.pickSel, len(picks)-1)-1, 0)
	case "down", "ctrl+n", "tab":
		m.pickSel = min(m.pickSel+1, max(len(picks)-1, 0))
	default:
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.pickSel = 0
			picks = m.filteredPicks()
		}
		m.tryTheme(picks)
		m.ensureVisible()
		return m, tea.Batch(cmd, askBackground())
	}
	m.tryTheme(picks)
	return m, askBackground()
}

// askBackground asks the terminal again whether its own background is light
// or dark, once the Terminal theme is showing: a painted theme had changed
// it, and the Terminal theme shades the selected row to suit it.
func askBackground() tea.Cmd {
	if theme.painted() {
		return nil
	}
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return tea.RequestBackgroundColor() })
}

// tryTheme shows the picker's selected theme without choosing it.
func (m *Model) tryTheme(picks []pick) {
	if len(picks) == 0 {
		return
	}
	if t, ok := themeByID(picks[min(m.pickSel, len(picks)-1)].id); ok {
		m.setTheme(t)
	}
}

// chooseTheme makes id the theme and keeps it in the config file.
func (m *Model) chooseTheme(id string) tea.Cmd {
	t, _ := themeByID(id)
	m.setTheme(t)
	m.themeID = t.ID
	if m.opt.SaveSetting == nil {
		return m.flash("Theme: "+t.Name+" (until you quit: there is no config file to keep it in)", false)
	}
	if err := m.opt.SaveSetting("theme", t.ID); err != nil {
		return m.flash("Theme: "+t.Name+", but it couldn't be saved: "+err.Error(), true)
	}
	return m.flash("Theme: "+t.Name, false)
}

// renderThemePicker is the picker's part of the footer: the filter and the
// themes, with what each is.
func (m Model) renderThemePicker(w int) string {
	picks := m.filteredPicks()
	lines := []string{sPrompt.Render("Theme  ") + m.input.View()}
	if len(picks) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render("   no theme matches")), "\n")
	}
	sel := min(m.pickSel, len(picks)-1)
	start := max(0, min(sel-pickerRows/2, len(picks)-pickerRows))
	end := min(len(picks), start+pickerRows)
	if start > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", start)))
	}
	for i := start; i < end; i++ {
		p := picks[i]
		t, _ := themeByID(p.id)
		check := "  "
		if p.on {
			check = sOK.Render("✓ ")
		}
		marker, name := "   ", p.name
		if i == sel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(p.name)
		}
		row := marker + check + name + sDim.Render("  "+themeNote(t))
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 72))[0]
		}
		lines = append(lines, row)
	}
	if more := len(picks) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	return strings.Join(lines, "\n")
}
