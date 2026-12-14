package tui

import (
	"context"
	"fmt"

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
	groups := []agenda.Group{{Key: groupSubOpen, Title: "Subtasks of " + quote(p), Tasks: open}}
	if len(done) > 0 {
		groups = append(groups, agenda.Group{Key: groupSubDone, Title: "Done", Tasks: done})
	}
	return groups, true
}

// reopen marks a completed subtask as not done; undo completes it again.
func (m *Model) reopen(t api.Task) tea.Cmd {
	st, when := m.st, *t.CompletedAt
	return m.run(t.ID, effReopen, "○ reopening", func(ctx context.Context) actionMsg {
		if _, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"completed_at": nil}); err != nil {
			return actionMsg{err: fmt.Errorf("reopen %s: %w", quote(t), err)}
		}
		return actionMsg{ok: "Reopened " + quote(t), undo: &undoEntry{desc: "reopen " + quote(t), run: func(ctx context.Context) error {
			_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"completed_at": when})
			return err
		}}}
	})
}
