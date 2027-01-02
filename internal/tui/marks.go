package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Marks: x or space marks a task, as OpenTodo ticks one, and the task keys
// then work on every marked task at once, with one undo for them all.
// shift+↓ and shift+↑ mark a range, ctrl+a marks the whole list and esc
// takes the marks off. Only tasks on the list shown can be marked.

// marks is the marked tasks, by id.
type marks struct {
	on map[string]bool
	// anchor is the task a range starts from, and added what the range being
	// extended marked, so that going back shrinks it.
	anchor string
	added  map[string]bool
	// place is the list the marks are on: another list starts without any.
	place string
}

func (m *Model) clearMarks() { m.marks = marks{place: m.place()} }

// place names the list shown.
func (m *Model) place() string {
	p := fmt.Sprint(m.view, "/", m.searchOn, "/", m.viewOn, m.viewID)
	for _, lv := range m.sub {
		p += "/" + lv.parentID
	}
	return p
}

// keepMarks drops the marks of tasks that left the list, and all of them
// once another list is shown.
func (m *Model) keepMarks() {
	if m.marks.place != m.place() {
		m.clearMarks()
		return
	}
	listed := map[string]bool{}
	for _, l := range m.lines {
		if l.kind == lineTask {
			listed[l.task.ID] = true
		}
	}
	for id := range m.marks.on {
		if !listed[id] {
			delete(m.marks.on, id)
		}
	}
	if !listed[m.marks.anchor] {
		m.marks.anchor, m.marks.added = "", nil
	}
}

func (m *Model) setMark(id string, on bool) {
	if !on {
		delete(m.marks.on, id)
		return
	}
	if m.marks.on == nil {
		m.marks.on = map[string]bool{}
	}
	m.marks.on[id] = true
}

// toggleMark marks the selected task, or takes its mark off.
func (m *Model) toggleMark() {
	if t, ok := m.selected(); ok {
		m.setMark(t.ID, !m.marks.on[t.ID])
		m.marks.anchor, m.marks.added = t.ID, nil
	}
}

// extendMarks moves the selection by one task and marks from where the range
// started to there.
func (m *Model) extendMarks(dir int) {
	t, ok := m.selected()
	if !ok {
		return
	}
	if m.marks.anchor == "" || len(m.marks.on) == 0 {
		m.marks.anchor, m.marks.added = t.ID, nil
	}
	m.moveCursor(dir)
	from := slices.IndexFunc(m.lines, func(l line) bool { return l.kind == lineTask && l.task.ID == m.marks.anchor })
	if from < 0 {
		return
	}
	for id := range m.marks.added {
		m.setMark(id, false)
	}
	m.marks.added = map[string]bool{}
	for i := min(from, m.cursor); i <= max(from, m.cursor); i++ {
		if l := m.lines[i]; l.kind == lineTask && !m.marks.on[l.task.ID] {
			m.setMark(l.task.ID, true)
			m.marks.added[l.task.ID] = true
		}
	}
}

func (m *Model) markAll() {
	for _, l := range m.lines {
		if l.kind == lineTask {
			m.setMark(l.task.ID, true)
		}
	}
}

// acting is the tasks a key works on: the marked ones in the list's order,
// or else the selected one.
func (m Model) acting() []api.Task {
	if len(m.marks.on) == 0 {
		if t, ok := m.selected(); ok {
			return []api.Task{t}
		}
		return nil
	}
	var out []api.Task
	seen := map[string]bool{}
	for _, l := range m.lines {
		// A view grouped by label lists a task under each of its labels.
		if l.kind == lineTask && m.marks.on[l.task.ID] && !seen[l.task.ID] {
			seen[l.task.ID] = true
			out = append(out, l.task)
		}
	}
	return out
}

// setTargets keeps the tasks a prompt is about.
func (m *Model) setTargets(ts []api.Task) { m.target, m.targets = ts[0], ts }

// targetName is what a prompt calls the tasks it is about.
func (m Model) targetName() string {
	if len(m.targets) > 1 {
		return plural(len(m.targets), "task")
	}
	return quote(m.target)
}

// topmost is ts without the tasks that go along with another one of them:
// below lists those of a task (its subtasks, for a deletion).
func topmost(ts []api.Task, below func(t api.Task) []api.Task) []api.Task {
	along := map[string]bool{}
	for _, t := range ts {
		for _, sub := range below(t) {
			along[sub.ID] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return along[t.ID] })
}

// batch collects the changes to several tasks, which forEach then runs as
// one action.
type batch struct {
	steps []batchStep
	notes []batchNote
	// leaving is the tasks the changes take out of their place in the list.
	leaving map[string]bool
	action  int // the number of the change (see nextAction)
}

type batchStep struct {
	id  string
	run func(ctx context.Context) actionMsg
}

// batchNote is what a task's change had to say instead of making it: that
// there is nothing to change, or, as an error, why it can't be made.
type batchNote struct {
	text  string
	isErr bool
}

// leave moves the selection off the tasks in leaving (see stepOff), once
// for all the tasks of a batch.
func (m *Model) leave(leaving map[string]bool) {
	if m.batch == nil {
		m.stepOff(leaving)
		return
	}
	for id := range leaving {
		m.batch.leaving[id] = true
	}
}

// forEach makes the change do to every task of ts: to one as it is, to
// several as one action with one undo. done says what was done to them, with
// %s for the tasks ("Completed %s"), and verb names it for the undo
// ("complete").
func (m *Model) forEach(ts []api.Task, done, verb string, do func(t api.Task) tea.Cmd) tea.Cmd {
	if len(ts) == 0 {
		return nil
	}
	if len(ts) == 1 {
		cmd := do(ts[0])
		m.unmarkMoving(ts)
		return cmd
	}
	busy := map[string]bool{}
	for _, t := range ts {
		if _, ok := m.pending[t.ID]; ok {
			busy[t.ID] = true
		}
	}
	b := &batch{leaving: map[string]bool{}, action: m.nextAction()}
	m.batch = b
	count := 0
	for _, t := range ts {
		if busy[t.ID] {
			b.notes = append(b.notes, batchNote{"Still saving " + quote(t) + "…", true})
			continue
		}
		if _, ok := m.pending[t.ID]; ok { // it goes along with its parent
			count++
			continue
		}
		steps := len(b.steps)
		do(t)
		if len(b.steps) > steps {
			count++
		}
	}
	m.batch = nil
	m.stepOff(b.leaving)
	m.unmarkMoving(ts)

	// What wasn't done, refusals first.
	refused := ""
	if i := slices.IndexFunc(b.notes, func(n batchNote) bool { return n.isErr }); i >= 0 {
		refused = b.notes[i].text
	}
	if len(b.steps) == 0 {
		switch {
		case refused != "":
			return m.flash(refused, true)
		case len(b.notes) > 0:
			return m.flash("Nothing to change: "+b.notes[0].text, false)
		}
		return m.flash("Nothing to change", false)
	}
	what := plural(count, "task")
	ok := strings.Replace(done, "%s", what, 1)
	if refused != "" {
		ok += " · " + refused
	}
	m.inflight++
	m.actions = b.action
	undoKey := keyName(m.keys.Undo)
	return func() tea.Msg {
		msg := runBatch(b.steps, ok, verb+" "+what, undoKey)
		msg.action = b.action
		return msg
	}
}

// runBatch runs steps one after another: a parent goes before its subtasks.
// Those that fail are named, and one undo, with undoKey, reverses the others.
func runBatch(steps []batchStep, ok, desc, undoKey string) actionMsg {
	msg := actionMsg{ok: ok}
	var undos []undoEntry
	var first error
	failed := 0
	for i, s := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		res := s.run(ctx)
		cancel()
		for _, u := range []*undoEntry{res.undo, res.keepUndo} {
			if u != nil {
				undos = append(undos, *u)
			}
		}
		if res.err == nil {
			continue
		}
		failed++
		msg.failed = append(msg.failed, s.id)
		if first == nil {
			first = res.err
		}
		var answer *api.Error
		if !errors.As(res.err, &answer) {
			// No answer from the server: don't wait for each of the others.
			for _, rest := range steps[i+1:] {
				failed++
				msg.failed = append(msg.failed, rest.id)
			}
			break
		}
	}
	if len(undos) > 0 {
		msg.undo = &undoEntry{desc: desc, run: func(ctx context.Context) error {
			ctx = context.WithoutCancel(ctx) // each has its own time
			var errs []error
			for _, u := range slices.Backward(undos) {
				uctx, cancel := context.WithTimeout(ctx, actionTimeout)
				errs = append(errs, u.run(uctx))
				cancel()
			}
			return errors.Join(errs...)
		}}
	}
	if first != nil {
		msg.ok = ""
		hint := ""
		if msg.undo != nil {
			hint = " (" + undoKey + " undoes the others)"
			msg.undo, msg.keepUndo = nil, msg.undo
		}
		msg.err = fmt.Errorf("%d of %d changes failed%s: %w", failed, len(steps), hint, first)
	}
	return msg
}

// unmarkMoving takes the marks off once the tasks go somewhere (done,
// deleted, moved). A change in place keeps them, for the next one.
func (m *Model) unmarkMoving(ts []api.Task) {
	for _, t := range ts {
		if p, ok := m.pending[t.ID]; ok && p.kind != effEdit {
			m.clearMarks()
			return
		}
	}
}
