package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Estimates: e sets how long a task is expected to take.

// parseEstimate reads a typed estimate: a length of time in minutes, or
// clear for the words that remove it.
func parseEstimate(s string) (minutes int, clear bool, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "none", "no", "no estimate", "clear", "remove", "-", "0", "0m", "0h":
		return 0, true, nil
	}
	n, ok := agenda.ParseDuration(s)
	switch {
	case !ok:
		return 0, false, errors.New("not a length of time: try 45, 30m, 2h, 1h30 or 1.5h")
	case n > agenda.MaxEstimate:
		return 0, false, errors.New("an estimate is 7 days at most")
	}
	return n, false, nil
}

// setEstimateExpr sets the estimate of every task of ts to what was typed.
func (m *Model) setEstimateExpr(ts []api.Task, expr string) tea.Cmd {
	minutes, _, err := parseEstimate(expr)
	if err != nil {
		return m.flash("“"+expr+"” is "+err.Error(), true)
	}
	done := "Estimate of %s: " + formatMinutes(minutes) + " each"
	if minutes == 0 {
		done = "No estimate for %s"
	}
	return m.forEach(ts, done, "estimate of", func(t api.Task) tea.Cmd { return m.setEstimate(t, minutes) })
}

// setEstimate gives t an estimate of minutes (0 for none); undo puts the
// old one back.
func (m *Model) setEstimate(t api.Task, minutes int) tea.Cmd {
	old := 0
	if t.Estimate != nil && *t.Estimate > 0 {
		old = *t.Estimate
	}
	if minutes == old {
		if minutes == 0 {
			return m.flash(quote(t)+" has no estimate", false)
		}
		return m.flash(quote(t)+" is already estimated at "+formatMinutes(minutes), false)
	}
	// null clears it: the API refuses 0.
	value := func(n int) any {
		if n == 0 {
			return nil
		}
		return n
	}
	st, pending, ok := m.st, "◷ "+formatMinutes(minutes), "Estimate of "+quote(t)+": "+formatMinutes(minutes)
	if minutes == 0 {
		pending, ok = "◷ none", "No estimate for "+quote(t)
	}
	return m.run(t.ID, effEdit, pending, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"estimate_minutes": value(minutes)}); err != nil {
			return actionMsg{err: fmt.Errorf("set estimate: %w", err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "estimate of " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"estimate_minutes": value(old)})
			return err
		}}}
	})
}
