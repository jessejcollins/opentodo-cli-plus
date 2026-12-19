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

// This Evening: E puts a task in it or takes it out, as Shift+E does in
// OpenTodo. Its date and time stay: a task due today moves to the This
// Evening group, one due another day goes there on that day. An overdue
// task comes to today first, as T would move it, since its evening is gone.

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
	today := m.today().Format(time.DateOnly)
	overdue := on && t.Due != nil && t.Due.Date < today
	series := overdue && t.IsSeries()
	dayName := agenda.DayTitle(today, m.today())
	if i := strings.Index(dayName, " · "); i > 0 {
		dayName = dayName[:i]
	}
	if overdue {
		if series && m.snap != nil {
			if why := agenda.SeriesDateTaken(m.snap.Tasks, t, today); why != "" {
				return m.flash(seriesDateRefusal(t, dayName, why), true)
			}
		}
		due := m.dueAfter(t, agenda.When{Date: today})
		fields["due"], old["due"] = due, *t.Due
		if series {
			shiftSeries(t, today, fields, old)
		}
		after.Due = &due
	}
	m.stayPut(after, m.focus)
	pending, ok := "☾ evening", "Put "+quote(t)+" in This Evening"
	// Due today, it changes group in Today: it moves.
	kind := effEdit
	if after.Due != nil && after.Due.Date == today {
		kind = effMove
	}
	switch {
	case overdue:
		ok = "Moved " + quote(t) + " to " + dayName + ", in This Evening"
		if series {
			ok += ", and it repeats from there"
		}
	case !on:
		pending, ok = "☀ today", "Took "+quote(t)+" out of This Evening"
	case t.Due == nil:
		ok += " (it shows there once it has a date)"
	case t.Due.Date != today:
		ok += ", for its day"
	}
	st := m.st
	return m.run(t.ID, kind, pending, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, fields); err != nil {
			var e *api.Error
			if series && errors.As(err, &e) && e.Code == "series_date_taken" {
				return actionMsg{err: errors.New(seriesDateRefusal(t, dayName, takenState(e.Message)))}
			}
			return actionMsg{err: fmt.Errorf("this evening: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "This Evening for " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, old)
			return err
		}}}
	})
}
