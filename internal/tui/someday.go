package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// isSomeday reports whether t is parked in Someday.
func isSomeday(t api.Task) bool { return agenda.IsSomeday(t) }

// setSomeday parks t in Someday, or brings it back, as n does in OpenTodo.
// Parking clears the due date and This Evening, as the app does, and so ends a
// repeat, which needs a date; bringing it back leaves it with no date.
func (m *Model) setSomeday(t api.Task, park bool) tea.Cmd {
	if isSomeday(t) == park {
		return nil
	}
	fields, old := map[string]any{}, map[string]any{}
	var label, ok string
	if !park {
		fields["start"], old["start"] = nil, "someday"
		label, ok = "out of Someday", "Brought "+quote(t)+" back from Someday"
	} else {
		fields["start"], old["start"] = "someday", ptrValue(t.Start)
		if t.Due != nil {
			fields["due"], old["due"] = nil, *t.Due
		}
		if t.Evening {
			fields["evening"], old["evening"] = false, true
		}
		label, ok = "Someday", "Parked "+quote(t)+" in Someday"
		if t.IsSeries() {
			fields["recurrence"], old["recurrence"] = nil, *t.Recurrence
			ok += " · it no longer repeats " + *t.Recurrence
		}
		// The task leaves the lists, but not the search, a saved view or
		// the subtask view, which can list it there.
		if !m.searchOn && !m.viewOn && len(m.sub) == 0 {
			m.leave(map[string]bool{t.ID: true})
		} else if m.viewOn && isByDayPlace(m.viewID) {
			after, start := t, "someday"
			after.Due, after.Start, after.Evening, after.Recurrence = nil, &start, false, nil
			m.stayPut(after, m.focus)
		}
	}
	st := m.st
	return m.run(t.ID, effMove, label, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, fields); err != nil {
			return actionMsg{err: fmt.Errorf("someday %s: %w", quote(t), err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "someday " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, old)
			return err
		}}}
	})
}

// duplicate copies t and its open subtasks right after it, as Shift+D does in
// OpenTodo, and selects the copy.
func (m *Model) duplicate(t api.Task) tea.Cmd {
	st, snap := m.st, m.snap
	undoKey := keyName(m.keys.Undo)
	return m.run("", effEdit, "", func(ctx context.Context) actionMsg {
		res, err := st.Duplicate(ctx, snap, t)
		if err != nil && res == nil {
			return actionMsg{err: fmt.Errorf("duplicate %s: %w", quote(t), err)}
		}
		undo := &undoEntry{desc: "duplicate " + quote(t), run: res.Undo}
		if err != nil {
			return actionMsg{err: fmt.Errorf("duplicate %s: %w (%s undoes it)", quote(t), err, undoKey), keepUndo: undo}
		}
		ok := "Duplicated " + quote(t)
		if res.Subtasks > 0 {
			ok += " with " + plural(res.Subtasks, "subtask")
		}
		return actionMsg{ok: ok, selectID: res.Copy.ID, undo: undo}
	})
}

// ptrValue is p's string, or nil (which clears a field) when p is nil or empty.
func ptrValue(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}
