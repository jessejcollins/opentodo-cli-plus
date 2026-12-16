package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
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

// effectWait is how much longer the newest effect should stay on screen
// before the list is loaded again and the rows move, so that a change is
// seen even when the server answers at once. Only rows that go somewhere
// wait: a change in place is drawn as soon as it is saved, and the row is
// free for the next key. A move waits longer, for its three chevrons.
func (m Model) effectWait() time.Duration {
	var wait time.Duration
	for _, p := range m.pending {
		switch p.kind {
		case effDone, effDelete:
			wait = max(wait, m.opt.EffectTime-time.Since(p.since))
		case effMove:
			wait = max(wait, m.opt.EffectTime*5/3-time.Since(p.since))
		}
	}
	return wait
}

// effectDoneMsg says an effect has been shown long enough.
type effectDoneMsg struct{}

// reloadAfterEffects loads the list again, once the effects on screen have
// been seen.
func (m *Model) reloadAfterEffects() tea.Cmd {
	if wait := m.effectWait(); wait > 0 {
		return tea.Tick(wait, func(time.Time) tea.Msg { return effectDoneMsg{} })
	}
	return m.load()
}
