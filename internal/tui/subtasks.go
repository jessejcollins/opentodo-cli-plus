package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// The groups of the subtask view.
const (
	groupSubOpen = "sub-open"
	groupSubDone = "sub-done"
)

// subLevel is one step into the subtask view: the task whose subtasks are
// shown, and where the cursor was in the list it was opened from.
type subLevel struct {
	parentID string
	cursor   int
}

func isSubGroup(g string) bool { return g == groupSubOpen || g == groupSubDone }

// subParent is the task whose subtasks are shown, if any.
func (m Model) subParent() (api.Task, bool) {
	if len(m.sub) == 0 {
		return api.Task{}, false
	}
	p, ok := m.byID[m.sub[len(m.sub)-1].parentID]
	return p, ok
}

// openSubtasks shows t's subtasks in place of the list; ← goes back.
func (m *Model) openSubtasks(t api.Task) tea.Cmd {
	if m.progress[t.ID].Total == 0 {
		return m.flash(quote(t)+" has no subtasks. "+keyName(m.keys.AddSubtask)+" adds one.", false)
	}
	m.sub = append(m.sub, subLevel{parentID: t.ID, cursor: m.cursor})
	m.details = false
	m.selID = ""
	m.top, m.cursor = 0, 0
	m.rebuild()
	return nil
}

// closeSubtasks goes back levels steps (all of them when levels < 0), and
// selects the task whose subtasks were shown.
func (m *Model) closeSubtasks(levels int) {
	if levels < 0 || levels > len(m.sub) {
		levels = len(m.sub)
	}
	if levels == 0 {
		return
	}
	back := m.sub[len(m.sub)-levels]
	m.sub = m.sub[:len(m.sub)-levels]
	m.details = false
	m.selID, m.cursor, m.top = back.parentID, back.cursor, 0
	m.rebuild()
}

// subtaskGroups lists the subtasks of the task shown: open ones, then
// completed ones. It returns false when that task is gone, and drops the
// levels that showed it.
func (m *Model) subtaskGroups() ([]agenda.Group, bool) {
	for len(m.sub) > 0 {
		if p, ok := m.subParent(); ok && p.DeletedAt == nil {
			break
		}
		m.sub = m.sub[:len(m.sub)-1]
	}
	p, ok := m.subParent()
	if !ok {
		return nil, false
	}
	var open, done []api.Task
	for _, c := range agenda.Children(m.snap.Tasks, p.ID) {
		if c.CompletedAt != nil {
			done = append(done, c)
		} else {
			open = append(open, c)
		}
	}
	title := "Subtasks of " + quote(p)
	if reopensSubtasks(p) {
		title += " · reopen when it repeats"
	}
	groups := []agenda.Group{{Key: groupSubOpen, Title: title, Tasks: open}}
	if len(done) > 0 {
		groups = append(groups, agenda.Group{Key: groupSubDone, Title: "Done", Tasks: done})
	}
	return groups, true
}

// canReopenSubtasks reports whether t can have its subtasks open again each
// time it repeats. As in OpenTodo, a habit can't: it keeps its own record of
// each day.
func canReopenSubtasks(t api.Task) bool { return t.IsSeries() && !t.Habit }

// reopensSubtasks reports whether t does.
func reopensSubtasks(t api.Task) bool { return canReopenSubtasks(t) && t.ReopenSubtasks }

// setReopenSubtasks sets whether t's completed subtasks open again each time
// it repeats ("Reopen subtasks when it repeats" in OpenTodo).
func (m *Model) setReopenSubtasks(t api.Task, on bool) tea.Cmd {
	switch {
	case t.IsOccurrenceRecord():
		return m.flash(quote(t)+" is one occurrence on its own: "+keyName(m.keys.ReopenSubtasks)+" works on the series", false)
	case !t.IsSeries():
		return m.flash(quote(t)+" doesn't repeat, so its subtasks have no reason to reopen", false)
	case t.Habit:
		return m.flash(quote(t)+" is a habit: OpenTodo doesn't reopen a habit's subtasks", false)
	case on && m.progress[t.ID].Total == 0:
		return m.flash(quote(t)+" has no subtasks to reopen. "+keyName(m.keys.AddSubtask)+" adds one.", false)
	case on == t.ReopenSubtasks:
		return m.flash(quote(t)+" has that setting already", false)
	}
	label, ok := "subtasks reopen", "Subtasks of "+quote(t)+" reopen each time it repeats"
	if !on {
		label, ok = "subtasks stay done", "Subtasks of "+quote(t)+" stay done when it repeats"
	}
	st := m.st
	return m.run(t.ID, effEdit, label, func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"reopen_subtasks": on}); err != nil {
			var e *api.Error
			if on && errors.As(err, &e) && e.Status == http.StatusBadRequest {
				return actionMsg{err: fmt.Errorf("the server refused it: reopening subtasks needs OpenTodo 1.21.1 or newer: %w", err)}
			}
			return actionMsg{err: fmt.Errorf("change the subtasks of %s: %w", quote(t), err)}
		}
		return actionMsg{ok: ok, undo: &undoEntry{desc: "subtasks setting of " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"reopen_subtasks": !on})
			return err
		}}}
	})
}

// subtasksFirst puts the subtasks of a task that reopens them before it, so
// that completing both leaves them open for the next time.
func (m *Model) subtasksFirst(ts []api.Task) []api.Task {
	below := map[string]bool{}
	for _, t := range ts {
		if reopensSubtasks(t) {
			for _, sub := range m.snap.Descendants(t.ID) {
				below[sub.ID] = true
			}
		}
	}
	var first, rest []api.Task
	for _, t := range ts {
		if below[t.ID] {
			first = append(first, t)
		} else {
			rest = append(rest, t)
		}
	}
	return append(first, rest...)
}

// reopen marks a completed subtask as not done; undo completes it again. One
// closed as Won't do in OpenTodo is also marked skipped, and that goes too:
// an open task with the mark would be missing from every saved view.
func (m *Model) reopen(t api.Task) tea.Cmd {
	st := m.st
	open, back := map[string]any{"completed_at": nil}, map[string]any{"completed_at": *t.CompletedAt}
	if t.Skipped {
		open["skipped"], back["skipped"] = false, true
	}
	return m.run(t.ID, effReopen, "○ reopening", func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, open); err != nil {
			return actionMsg{err: fmt.Errorf("reopen %s: %w", quote(t), err)}
		}
		return actionMsg{ok: "Reopened " + quote(t), undo: &undoEntry{desc: "reopen " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, back)
			return err
		}}}
	})
}
