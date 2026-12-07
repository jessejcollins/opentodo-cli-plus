package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// newNotesEditor is the editor N opens: a few lines that grow with the notes.
// enter saves, like every other prompt, so a new line is shift+enter where
// the terminal tells it from enter, and alt+enter or ctrl+j anywhere else.
// The footer names the one that works (see Model.shiftEnter).
func newNotesEditor() textarea.Model {
	ta := textarea.New()
	ta.Prompt = "  "
	ta.ShowLineNumbers = false
	ta.Placeholder = "notes for this task"
	ta.DynamicHeight, ta.MinHeight, ta.MaxHeight = true, 3, 8
	ta.MaxContentHeight = 2000 // long notes scroll; they aren't cut at MaxHeight
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("ctrl+j", "alt+enter", "shift+enter"))
	st := ta.Styles()
	st.Focused.CursorLine = lipgloss.NewStyle() // no band across the cursor's line
	st.Focused.Placeholder = sDim
	ta.SetStyles(st)
	ta.SetWidth(76) // until the window's size is known
	return ta
}

// openNotes starts editing t's notes, with the cursor at their end.
func (m *Model) openNotes(t api.Task) tea.Cmd {
	if store.Unreadable(t.Description) {
		return m.flash("The notes of "+quote(t)+" can't be read here, so they can't be edited", true)
	}
	m.target, m.mode, m.preview = t, modeNotes, nil
	m.notes.SetValue(t.Description)
	m.ensureVisible()
	return m.notes.Focus()
}

// updateNotes handles keys in the notes editor: enter saves, esc cancels and
// the rest is editing.
func (m Model) updateNotes(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		return m, nil
	case "enter", "ctrl+s":
		t, notes := m.target, m.notes.Value()
		m.endInput()
		return m, m.setNotes(t, notes)
	}
	var cmd tea.Cmd
	m.notes, cmd = m.notes.Update(msg)
	m.ensureVisible() // the editor grows with its lines
	return m, cmd
}

// setNotes saves notes as t's notes; empty notes remove them. Spaces and
// blank lines around them are dropped.
func (m *Model) setNotes(t api.Task, notes string) tea.Cmd {
	notes = strings.TrimSpace(notes)
	old := strings.TrimSpace(t.Description)
	if notes == old {
		return nil
	}
	ok := "Saved the notes of " + quote(t)
	switch {
	case notes == "":
		ok = "Removed the notes of " + quote(t)
	case old == "":
		ok = "Added notes to " + quote(t)
	}
	st, snap := m.st, m.snap
	return m.run(t.ID, "✎", func(ctx context.Context) actionMsg {
		if err := st.SetNotes(ctx, snap, t, notes); err != nil {
			return actionMsg{err: fmt.Errorf("save the notes of %s: %w", quote(t), err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "notes of " + quote(t), run: func(ctx context.Context) error {
			return st.SetNotes(ctx, snap, t, t.Description)
		}}}
	})
}
