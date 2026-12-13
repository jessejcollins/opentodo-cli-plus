package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// This Evening: E puts a task in it or takes it out, as Shift+E does in
// OpenTodo. Its date and time stay: a task due today moves to the This
// Evening group, one due another day goes there on that day.

// setEvening puts t in This Evening, or takes it out.
func (m *Model) setEvening(t api.Task, on bool) tea.Cmd {
	if t.Evening == on {
		return nil
	}
	fields, old := map[string]any{"evening": on}, map[string]any{"evening": t.Evening}
	if on {
		// Evening is a part of the day of its own: no morning or afternoon.
		fields["day_part"], old["day_part"] = nil, orNull(t.DayPart)
	}
	after := t
	after.Evening = on
	if on {
		after.DayPart = nil
	}
	m.stayPut(after, m.focus)
	pending, ok := "☾ evening", "Put "+quote(t)+" in This Evening"
	// Due today, it changes group in Today: it moves.
	kind := effEdit
	if t.Due != nil && t.Due.Date == m.today().Format(time.DateOnly) {
		kind = effMove
	}
	switch {
	case !on:
		pending, ok = "☀ today", "Took "+quote(t)+" out of This Evening"
	case t.Due == nil:
		ok += " (it shows there once it has a date)"
	case t.Due.Date != m.today().Format(time.DateOnly):
		ok += ", for its day"
	}
	st := m.st
	return m.run(t.ID, kind, pending, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, fields); err != nil {
			return actionMsg{err: fmt.Errorf("this evening: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "This Evening for " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, old)
			return err
		}}}
	})
}
