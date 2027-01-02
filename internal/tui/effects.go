package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// Row effects: while a change to a task is being saved, its row shows what
// kind of change it is, until the list is loaded again and the task is
// drawn where it now belongs.

type effect int

const (
	// effEdit is a change made in place (priority, labels, notes…): the title
	// stays as it is, and the new value shows at the right.
	effEdit effect = iota
	// effDone is a completion: a tick, and the title struck through.
	effDone
	// effReopen brings a completed task back: an open circle, a plain title.
	effReopen
	// effDelete is a deletion: a red cross, and the title struck through in red.
	effDelete
	// effMove sends the task somewhere else (another day, project or group):
	// the title dims and chevrons grow, one at a time, toward where it is
	// going.
	effMove
)

// pendingRow is a task with a change on its way to the server.
type pendingRow struct {
	kind  effect
	label string    // what is being done: "✓ done", "Tomorrow", "p2"…
	since time.Time // when it started, for the time an effect is shown
	frame int       // the spinner frame it started on, for a move's chevrons
	// action is the number of the change, and done is set once it is saved.
	action int
	done   bool
	// saved is closed once the server has answered; nil when nobody can
	// wait for it.
	saved chan struct{}
}

// chevrons are a move's steps: > then >> then >>>, which stays until the
// task has moved.
var chevrons = []string{">  ", ">> ", ">>>"}

// chevronFrames is how many spinner frames (12 a second) each chevron step
// lasts: a quarter of a second.
const chevronFrames = 3

// effectLabel is a pending row's label, drawn for its kind and the current
// frame.
func (m Model) effectLabel(p pendingRow) string {
	switch p.kind {
	case effMove:
		step := min(max(m.frame-p.frame, 0)/chevronFrames, len(chevrons)-1)
		return sPending.Render(chevrons[step] + " " + p.label)
	case effDelete:
		return sGone.UnsetStrikethrough().Render(p.label)
	}
	return sPending.Render(p.label)
}

// effectTime is how long an effect of kind stays on screen at least, before
// the list is loaded again and the row moves, so that a change is seen even
// when the server answers at once. Only rows that go somewhere wait: a change
// in place is drawn as soon as it is saved, and the row is free for the next
// key. A move waits longer, for its three chevrons.
func (m Model) effectTime(kind effect) time.Duration {
	switch kind {
	case effDone, effDelete:
		return m.opt.EffectTime
	case effMove:
		return m.opt.EffectTime * 5 / 3
	}
	return 0
}

// effectLeft is how much longer p's effect has to be seen.
func (m Model) effectLeft(p pendingRow) time.Duration {
	return m.effectTime(p.kind) - time.Since(p.since)
}

// Reloading. Each changed row goes once its own effect was seen and a list
// that has its change is there, whatever keys were pressed on other tasks
// since. The whole account is in a list, so only one is asked for at a time:
// what changes meanwhile waits for the next one.

// nextAction numbers the action that is about to start, or that the batch is.
func (m *Model) nextAction() int {
	if m.batch != nil {
		return m.batch.action
	}
	return m.actions + 1
}

// markSaved marks the rows of action as saved, and reports whether it has any.
func (m *Model) markSaved(action int) (any bool) {
	for id, p := range m.pending {
		if p.action == action {
			p.done, any = true, true
			m.pending[id] = p
		}
	}
	return any
}

// drop takes back the change action, which won't be saved after all: its rows
// are as they were.
func (m *Model) drop(action int) {
	for id, p := range m.pending {
		if p.action == action {
			if p.saved != nil {
				close(p.saved)
			}
			delete(m.pending, id)
		}
	}
	m.inflight--
	m.rebuild()
}

// effectDoneMsg says that the effect of some row has been seen.
type effectDoneMsg struct{}

// reloadChanged loads the list again when a saved row's effect has been seen,
// or looks again when the first one has.
func (m *Model) reloadChanged() tea.Cmd {
	first, changed := time.Duration(0), false
	for _, p := range m.pending {
		if p.done && (!changed || m.effectLeft(p) < first) {
			first, changed = m.effectLeft(p), true
		}
	}
	if !changed || m.loading { // the answer to that load looks again
		return nil
	}
	if first <= 0 {
		return m.load()
	}
	now := time.Now()
	if at := now.Add(first); !m.wake.After(now) || at.Before(m.wake) {
		m.wake = at
		return tea.Tick(first, func(time.Time) tea.Msg { return effectDoneMsg{} })
	}
	return nil // one that comes sooner is on its way
}

// savedSince reports whether a row was saved since the last load began.
func (m Model) savedSince() bool {
	for id, p := range m.pending {
		if p.done && m.covered[id] != p.action {
			return true
		}
	}
	return false
}

// reload loads the list again, after the one on its way if there is one.
func (m *Model) reload() tea.Cmd {
	if m.loading {
		m.reloadQueued = true
		return nil
	}
	return m.load()
}

// settle takes the effect off the rows whose change is in snap. Of the
// others, snap gets the task as it was: it is still being saved, or its
// effect wasn't seen yet.
func (m *Model) settle(snap *store.Snapshot) {
	hold := map[string]bool{}
	for id, p := range m.pending {
		if m.covered[id] == p.action && p.done && m.effectLeft(p) <= 0 {
			delete(m.pending, id)
		} else {
			hold[id] = true
		}
	}
	if len(hold) == 0 || m.snap == nil {
		return
	}
	at := make(map[string]int, len(hold))
	for i, t := range snap.Tasks {
		if hold[t.ID] {
			at[t.ID] = i
		}
	}
	for _, t := range m.snap.Tasks {
		if i, ok := at[t.ID]; ok {
			snap.Tasks[i] = t
		} else if hold[t.ID] { // deleted
			snap.Tasks = append(snap.Tasks, t)
		}
	}
}
