package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Deadlines: d sets the day a task must be done by, which is separate from
// the day it is planned for.

// deadlineOf is t's deadline as YYYY-MM-DD, or "" when it has none.
func deadlineOf(t api.Task) string {
	if t.Deadline == nil {
		return ""
	}
	return *t.Deadline
}

// parseDeadline reads a typed deadline: a day, or clear for the words that
// remove it.
func parseDeadline(s string, today time.Time) (date string, clear bool, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none", "no", "no deadline", "clear", "remove", "-":
		return "", true, nil
	}
	date, ok := agenda.ParseDate(s, today)
	if !ok {
		return "", false, errors.New("not a day: try fri, tomorrow, +3, 12-24 or 2026-12-24")
	}
	return date, false, nil
}

// setDeadlineExpr sets the deadline of every task of ts to what was typed.
func (m *Model) setDeadlineExpr(ts []api.Task, expr string) tea.Cmd {
	date, _, err := parseDeadline(expr, m.today())
	if err != nil {
		return m.flash("“"+expr+"” is "+err.Error(), true)
	}
	done := "Deadline for %s: " + agenda.DayTitle(date, m.today())
	if date == "" {
		done = "No deadline for %s"
	}
	return m.forEach(ts, done, "deadline of", func(t api.Task) tea.Cmd { return m.setDeadline(t, date) })
}

// setDeadline makes date ("" for none) t's deadline; undo puts the old one
// back. The due date stays as it is.
func (m *Model) setDeadline(t api.Task, date string) tea.Cmd {
	old, now := deadlineOf(t), m.today()
	if date == old {
		if date == "" {
			return m.flash(quote(t)+" has no deadline", false)
		}
		return m.flash(quote(t)+" is already due by "+agenda.DayTitle(date, now), false)
	}
	// null clears it.
	value := func(d string) any {
		if d == "" {
			return nil
		}
		return d
	}
	st, pending, ok := m.st, "⚑ "+shortDate(date, now), quote(t)+" is due by "+agenda.DayTitle(date, now)
	if date == "" {
		pending, ok = "⚑ none", "No deadline for "+quote(t)
	}
	return m.run(t.ID, effEdit, pending, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"deadline": value(date)}); err != nil {
			return actionMsg{err: fmt.Errorf("set deadline: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "deadline of " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"deadline": value(old)})
			return err
		}}}
	})
}
