package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// The focus timer's settings: a screen of its own, from the settings and from
// the Focus screen. They are OpenTodo's, for all the user's devices.

// timerSetting is one of them. Enter goes to the next choice, or asks for a
// value when there is a parse.
type timerSetting struct {
	name, field string
	value       func(p timer.Settings) string
	next        func(p timer.Settings) map[string]any
	// typed is the value as it is typed, and parse what is stored for it.
	typed func(p timer.Settings) string
	parse func(typed string) (any, error)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// numberSetting is a setting with a number, of unit.
func numberSetting(name, field, unit string, of func(p timer.Settings) int) timerSetting {
	lo, hi := timer.Limits(field)
	return timerSetting{
		name: name, field: field,
		value: func(p timer.Settings) string { return plural(of(p), unit) },
		typed: func(p timer.Settings) string { return strconv.Itoa(of(p)) },
		parse: func(typed string) (any, error) {
			n, err := strconv.Atoi(typed)
			if err != nil || n < lo || n > hi {
				return nil, fmt.Errorf("a number from %d to %d", lo, hi)
			}
			return n, nil
		},
	}
}

func timerSettings() []timerSetting {
	return []timerSetting{
		{
			name: "Timer", field: timer.FieldMode,
			value: func(p timer.Settings) string {
				return session.ModeName(p.Mode) + sDim.Render("  "+map[timer.Mode]string{
					timer.Pomodoro:  "work, a short break, and now and then a long one",
					timer.Flowtime:  "counts up until you stop, then a break to match",
					timer.Countdown: "asks how long each time",
				}[p.Mode])
			},
			next: func(p timer.Settings) map[string]any { return map[string]any{timer.FieldMode: nextMode(p.Mode)} },
		},
		numberSetting("Work", timer.FieldWork, "minute", func(p timer.Settings) int { return p.WorkMinutes }),
		numberSetting("Short break", timer.FieldShortBreak, "minute", func(p timer.Settings) int { return p.ShortMinutes }),
		numberSetting("Long break", timer.FieldLongBreak, "minute", func(p timer.Settings) int { return p.LongMinutes }),
		numberSetting("Long break after", timer.FieldLongEvery, "session", func(p timer.Settings) int { return p.LongEvery }),
		{
			name: "Start breaks by themselves", field: timer.FieldAutoStart,
			value: func(p timer.Settings) string { return onOff(p.AutoBreaks) },
			next: func(p timer.Settings) map[string]any {
				return map[string]any{timer.FieldAutoStart: timer.AutoStart(!p.AutoBreaks, p.AutoWork)}
			},
		},
		{
			name: "Start sessions by themselves", field: timer.FieldAutoStart,
			value: func(p timer.Settings) string { return onOff(p.AutoWork) },
			next: func(p timer.Settings) map[string]any {
				return map[string]any{timer.FieldAutoStart: timer.AutoStart(p.AutoBreaks, !p.AutoWork)}
			},
		},
		{
			name: "Flowtime break", field: timer.FieldFlowRatio,
			value: func(p timer.Settings) string {
				return fmt.Sprintf("1:%d", p.FlowRatio) + sDim.Render(fmt.Sprintf("  a minute for each %d of work", p.FlowRatio))
			},
			next: func(p timer.Settings) map[string]any { return map[string]any{timer.FieldFlowRatio: p.FlowRatio%6 + 1} },
		},
		{
			name: "Countdown lengths", field: timer.FieldPresets,
			value: func(p timer.Settings) string { return presetList(p.Presets) + sDim.Render("  minutes, to choose from") },
			typed: func(p timer.Settings) string { return presetList(p.Presets) },
			parse: parsePresets,
		},
		{
			name: "Sound", field: timer.FieldSound,
			value: func(p timer.Settings) string {
				switch {
				case !p.Sound:
					return "off"
				case p.LongAlert:
					return "long" + sDim.Render("  the terminal's bell, until a key or ten seconds")
				}
				return "short" + sDim.Render("  the terminal's bell, once")
			},
			next: func(p timer.Settings) map[string]any {
				switch {
				case !p.Sound:
					return map[string]any{timer.FieldSound: "on", timer.FieldAlert: "short"}
				case !p.LongAlert:
					return map[string]any{timer.FieldAlert: "long"}
				}
				return map[string]any{timer.FieldSound: "off"}
			},
		},
	}
}

func presetList(minutes []int) string {
	var out []string
	for _, n := range minutes {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, ", ")
}

// parsePresets reads one to four lengths, with commas or spaces between.
func parsePresets(typed string) (any, error) {
	wrong := fmt.Errorf("one to four lengths from %d to %d minutes, such as 10, 20, 40", timer.CountdownLeast, timer.CountdownMost)
	parts := strings.FieldsFunc(typed, func(r rune) bool { return r == ',' || r == ' ' })
	if len(parts) == 0 || len(parts) > 4 {
		return nil, wrong
	}
	for _, p := range parts {
		if n, err := strconv.Atoi(p); err != nil || n < timer.CountdownLeast || n > timer.CountdownMost {
			return nil, wrong
		}
	}
	return strings.Join(parts, ","), nil
}

// timerSummary is the timer in a few words, for its row in the settings.
func (m Model) timerSummary() string {
	s := m.opt.Session
	if s == nil {
		return "not available"
	}
	if !s.Known() {
		return "OpenTodo's" + sDim.Render("  Pomodoro, Flowtime or Countdown")
	}
	p := s.Prefs()
	out := session.ModeName(p.Mode)
	if p.Mode == timer.Pomodoro {
		out += sDim.Render(fmt.Sprintf("  %d minutes, then %d or %d of break", p.WorkMinutes, p.ShortMinutes, p.LongMinutes))
	}
	return out
}

func (m *Model) openTimerSettings() tea.Cmd {
	s := m.opt.Session
	if s == nil {
		return nil
	}
	m.mode, m.status = modeTimerSettings, ""
	m.ensureVisible()
	return m.syncTimer()
}

func (m Model) updateTimerSettings(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := timerSettings()
	switch msg.String() {
	case "esc", "ctrl+c", "q", ",", "left", "h":
		m.endInput()
		if !m.timer.open {
			return m, m.openSettings()
		}
		return m, nil
	case "up", "k", "ctrl+p", "shift+tab":
		m.timer.setting = max(m.timer.setting-1, 0)
	case "down", "j", "ctrl+n", "tab":
		m.timer.setting = min(m.timer.setting+1, len(rows)-1)
	case "enter", "space", "right", "l":
		if m.timer.busy || !m.opt.Session.Known() {
			return m, m.syncTimer()
		}
		row, p := rows[m.timer.setting], m.opt.Session.Prefs()
		if row.parse != nil {
			return m, m.startInput(modeTimerValue, "", row.typed(p))
		}
		return m, m.setTimerPrefs(row.next(p))
	default:
		if key.Matches(msg, m.keys.Settings) {
			m.endInput()
		}
	}
	return m, nil
}

// updateTimerValue is the prompt for a setting's value.
func (m Model) updateTimerValue(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	row := timerSettings()[m.timer.setting]
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		m.mode = modeTimerSettings
		m.ensureVisible()
		return m, nil
	case "enter":
		typed := strings.TrimSpace(m.input.Value())
		var fields map[string]any
		if typed != "" {
			v, err := row.parse(typed)
			if err != nil {
				return m, nil // the prompt says why
			}
			fields = map[string]any{row.field: v}
		}
		m.endInput()
		m.mode = modeTimerSettings
		m.ensureVisible()
		if fields == nil {
			return m, nil // it stays as it is
		}
		return m, m.setTimerPrefs(fields)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// setTimerPrefs saves settings of the timer in OpenTodo.
func (m *Model) setTimerPrefs(fields map[string]any) tea.Cmd {
	return m.timerDo(func(ctx context.Context, s *session.Session, _ string) timerMsg {
		return timerAnswer("change the timer's settings", "", s.SetPrefs(ctx, fields))
	})
}

// timerValueHint says what the setting being typed takes, louder when it isn't
// that.
func (m Model) timerValueHint() string {
	row := timerSettings()[m.timer.setting]
	_, takes := row.parse("")
	if typed := strings.TrimSpace(m.input.Value()); typed != "" {
		if _, err := row.parse(typed); err != nil {
			return sErr.Render(takes.Error())
		}
	}
	return sDim.Render(takes.Error())
}

func (m Model) renderTimerSettings(w int) string {
	title := sPrompt.Render("Focus timer")
	if m.timer.busy {
		title += "  " + m.spin.View()
	}
	lines := []string{title}
	if !m.opt.Session.Known() {
		if !m.timer.reading {
			return title + "\n" + sErr.Render("✗  ") + wrapError(m.timer.failed, w-3) + "\n" + sDim.Render("   enter tries again")
		}
		return title + "\n" + sDim.Render("   Reading your settings from OpenTodo, just this once… "+m.readingPart()) +
			"\n" + sDim.Render("   You can go back meanwhile.")
	}
	rows, p, nameW := timerSettings(), m.opt.Session.Prefs(), 0
	for _, r := range rows {
		nameW = max(nameW, lipgloss.Width(r.name))
	}
	for i, r := range rows {
		marker, name := "   ", sDim.Render(r.name)
		if i == m.timer.setting {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(r.name)
		}
		value := r.value(p)
		if i == m.timer.setting && m.mode == modeTimerValue {
			value = m.input.View()
		}
		row := marker + name + strings.Repeat(" ", nameW-lipgloss.Width(r.name)+3) + value
		if i == m.timer.setting {
			row = m.highlight([]string{row}, true, min(w, 84))[0]
		}
		lines = append(lines, row)
	}
	if m.status != "" && m.statusErr {
		lines = append(lines, sErr.Render("✗  ")+wrapError(m.status, w-3))
	}
	return strings.Join(lines, "\n")
}
