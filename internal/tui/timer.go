package tui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// The Focus screen: one task, the time left, and what comes next. F on a task
// starts a session on it, and g F opens the screen. The session is the one
// that OpenTodo's apps show (see internal/session), so it goes on when the
// screen closes, and when otclip does.

const (
	// timerPoll is how often otclip asks what other devices did to a session
	// that runs. OpenTodo asks not to do so more often.
	timerPoll = 30 * time.Second
	// justEnded is how long the header says that a session is over.
	justEnded = 10 * time.Minute
	// ringLate is how late the end of a session still rings. After more, this
	// computer was asleep.
	ringLate = 2 * time.Minute
	// longRings is how many times the long sound rings, once a second.
	longRings = 10
	// noTask, as the task to show, is none: today's focus is done.
	noTask = "-"
)

// timerState is the Focus screen's part of the model.
type timerState struct {
	open bool // it stands in place of the list
	// task is the one to show while no session runs; empty is the session's.
	task string
	// start is a task that F was pressed on before otclip knew the session
	// and the settings: it starts once they are here.
	start string
	// reading is set while the account's history is read, the first time.
	reading bool
	busy    bool // a change is on its way
	// ending is set while the end of a run is worked out.
	ending bool
	// last is the session as noticed last, and loadRev its rev when the
	// tasks began to load.
	last    session.State
	loadRev string
	worked  session.Worked
	failed  string // why the last exchange in the background didn't work
	polled  time.Time
	rings   int // how many times to ring still
	// setting is the row selected in the timer's settings.
	setting int
}

type (
	// timerMsg is the answer to a change of the session, or to a sync.
	timerMsg struct {
		acted  bool // the user did it, and waits for it
		ok     string
		err    error
		undo   *undoEntry
		worked *session.Worked
	}
	// timerReadMsg says that the first time is over, or failed.
	timerReadMsg struct{ err error }
	timerPollMsg struct{}
	timerRingMsg struct{}
)

// moreMinutes are the two lengths that a session that just ended can go on for.
var moreMinutes = [2]int{5, 15}

// timerModes are the timers, in the order that m goes through them.
var timerModes = []timer.Mode{timer.Pomodoro, timer.Flowtime, timer.Countdown}

// nextMode is the timer after mode, around to the first one.
func nextMode(mode timer.Mode) timer.Mode {
	return timerModes[(slices.Index(timerModes, mode)+1)%len(timerModes)]
}

// timerSession is the session now, if there is one.
func (m Model) timerSession() session.State {
	if m.opt.Session == nil {
		return session.State{}
	}
	return m.opt.Session.State()
}

// timerTaskID is the task the Focus screen is about, or "".
func (m Model) timerTaskID() string {
	st := m.timerSession()
	if st.Underway() || m.timer.task == "" {
		return st.Task
	}
	if m.timer.task == noTask {
		return ""
	}
	return m.timer.task
}

// timerTask is that task, while it is open.
func (m Model) timerTask() (api.Task, bool) {
	t, ok := m.byID[m.timerTaskID()]
	return t, ok && t.CompletedAt == nil && t.DeletedAt == nil
}

// taskName is a task's title in quotes, for a message.
func (m Model) taskName(id string) string {
	if t, ok := m.byID[id]; ok {
		return quote(t)
	}
	return "a task that isn't listed here"
}

// nextFocus is the open task that comes after id in today's focus, or "" when
// there is no other.
func (m Model) nextFocus(id string) string {
	return timer.NextTask(m.focus, id, func(id string) bool {
		t, ok := m.byID[id]
		return ok && t.CompletedAt == nil
	})
}

// over reports whether the session ended moments ago.
func over(st session.State, now int64) bool {
	return st.Phase == timer.Over && now-st.Ended.At < justEnded.Milliseconds()
}

// openTimer shows the Focus screen. A session that runs comes first, then task,
// then a session that is over, and at last today's focus.
func (m *Model) openTimer(task string) tea.Cmd {
	m.timer.open, m.mode, m.showHelp = true, modeTimer, false
	if !m.statusErr {
		m.status = "" // such as that a session is over, which the screen says
	}
	m.timer.task = ""
	if st := m.timerSession(); !st.Underway() && (task != "" || !over(st, m.opt.Session.Now())) {
		m.timer.task = task
		if task == "" {
			m.timer.task = m.nextFocus("")
			if t, ok := m.selected(); m.timer.task == "" && ok && t.CompletedAt == nil && t.DeletedAt == nil {
				m.timer.task = t.ID
			}
			if m.timer.task == "" {
				m.timer.task = noTask
			}
		}
	}
	m.ensureVisible()
	return m.syncTimer()
}

// syncTimer asks what other devices did, or for all there is the first time.
func (m *Model) syncTimer() tea.Cmd {
	if !m.opt.Session.Known() {
		return m.readTimer()
	}
	return m.timerSync()
}

// readTimer reads the session and the settings for the first time. That goes
// through the account's whole history, which can take minutes, so it goes on
// in the background: also when the Focus screen closes, and from where it was
// when otclip starts again.
func (m *Model) readTimer() tea.Cmd {
	if m.timer.reading {
		return nil
	}
	m.timer.reading, m.timer.failed = true, ""
	return m.readTimerCmd()
}

func (m Model) readTimerCmd() tea.Cmd {
	s := m.opt.Session
	return func() tea.Msg { return timerReadMsg{s.Sync(context.Background())} } // each request has its own limit
}

func (m Model) gotTimerRead(msg timerReadMsg) (tea.Model, tea.Cmd) {
	m.timer.reading = false
	if msg.err != nil && !m.opt.Session.Known() {
		m.timer.failed = msg.err.Error() // the next poll goes on, or space
		return m, nil
	}
	cmds := []tea.Cmd{m.watchTimer()}
	if t, ok := m.byID[m.timer.start]; ok && m.timer.open {
		m.timer.start = ""
		cmds = append(cmds, m.startTimer(t))
	} else if m.timer.open {
		cmds = append(cmds, m.timerSync()) // for the time worked
	} else {
		cmds = append(cmds, m.flash("The focus timer is ready: "+keyName(m.keys.Timer)+" on a task starts a session", false))
	}
	m.ensureVisible()
	return m, tea.Batch(cmds...)
}

// readingPart is how much of the first time is done: "43%", or "".
func (m Model) readingPart() string {
	if part, ok := m.opt.Session.Progress(); ok {
		return fmt.Sprintf("%d%%", int(part*100))
	}
	return ""
}

// closeTimer goes back to the list. The session goes on.
func (m *Model) closeTimer() {
	m.timer.open, m.timer.start, m.mode = false, "", modeNormal
	m.ensureVisible()
	m.askUpdate()
}

// timerSync reads what other devices did, and the time worked today for the
// Focus screen.
func (m Model) timerSync() tea.Cmd {
	s, open := m.opt.Session, m.timer.open
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		msg := timerMsg{err: s.Sync(ctx)}
		if open {
			msg.addWorked(ctx, s)
		}
		return msg
	}
}

// addWorked adds the time worked today, which only the Focus screen shows. It
// says nothing when there is no answer.
func (msg *timerMsg) addWorked(ctx context.Context, s *session.Session) {
	if w, err := s.Today(ctx); msg.err == nil && err == nil {
		msg.worked = &w
	}
}

// timerDo changes the session, one change at a time. fn gets the name of the
// session the user sees, so that it doesn't change another one.
func (m *Model) timerDo(fn func(ctx context.Context, s *session.Session, seen string) timerMsg) tea.Cmd {
	s := m.opt.Session
	if m.timer.busy || !s.Known() {
		return nil
	}
	m.timer.busy = true
	seen := s.State().Rev
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		msg := fn(ctx, s, seen)
		msg.acted = true
		msg.addWorked(ctx, s)
		return msg
	}
}

// timerAct is timerDo for the changes with nothing to say but a note.
func (m *Model) timerAct(what string, fn func(s *session.Session, ctx context.Context, seen string) (string, error)) tea.Cmd {
	return m.timerDo(func(ctx context.Context, s *session.Session, seen string) timerMsg {
		note, err := fn(s, ctx, seen)
		return timerAnswer(what, note, err)
	})
}

func timerAnswer(what, note string, err error) timerMsg {
	switch {
	case errors.Is(err, session.ErrMoved):
		return timerMsg{err: err}
	case err != nil:
		return timerMsg{err: fmt.Errorf("%s: %w", what, err)}
	case note != "":
		return timerMsg{err: fmt.Errorf("the timer runs, but %s", note)}
	}
	return timerMsg{}
}

func (m Model) gotTimer(msg timerMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if msg.acted {
		m.timer.busy = false
	}
	if msg.worked != nil {
		m.timer.worked = *msg.worked
	}
	m.timer.failed = ""
	switch {
	case msg.err != nil && msg.acted:
		cmds = append(cmds, m.flash(msg.err.Error(), !errors.Is(msg.err, session.ErrMoved)))
	case msg.err != nil:
		m.timer.failed = msg.err.Error() // which only the Focus screen shows
	case msg.ok != "":
		cmds = append(cmds, m.flash(msg.ok, false))
	}
	if msg.undo != nil {
		m.undo, m.redo = append(m.undo, *msg.undo), nil
	}
	cmds = append(cmds, m.watchTimer())
	m.ensureVisible()
	return m, tea.Batch(cmds...)
}

// startTimer is F: it starts a session on t and shows it. A Countdown asks
// for its length first.
func (m *Model) startTimer(t api.Task) tea.Cmd {
	s := m.opt.Session
	if s == nil || m.timer.busy {
		return nil
	}
	if !s.Known() {
		cmd := m.openTimer(t.ID)
		m.timer.start = t.ID
		return cmd
	}
	st := s.State()
	if st.Underway() && st.Task == t.ID {
		return m.openTimer("")
	}
	m.timer.open, m.mode, m.showHelp = true, modeTimer, false
	if m.timerTaskID() != t.ID {
		m.timer.task = t.ID
	}
	m.ensureVisible()
	if s.Prefs().Mode == timer.Countdown {
		m.target = t
		return m.startInput(modeTimerLength, "", fmt.Sprint(s.CountdownMinutes()))
	}
	return m.startSession(t, 0)
}

func (m *Model) startSession(t api.Task, minutes int) tea.Cmd {
	undoKey := keyName(m.keys.Undo)
	names := map[string]string{}
	if st := m.timerSession(); !st.None() {
		names[st.Task] = m.taskName(st.Task)
	}
	return m.timerDo(func(ctx context.Context, s *session.Session, seen string) timerMsg {
		left, note, err := s.Start(ctx, seen, t.ID, minutes)
		msg := timerAnswer("start the timer", note, err)
		if left != nil && err == nil {
			if msg.err == nil {
				msg.ok = "Left " + names[left.TaskID()] + ": " + undoKey + " goes back to it"
			}
			msg.undo = &undoEntry{desc: "focus on " + quote(t), run: func(ctx context.Context) error { return s.Restore(ctx, left) }}
		}
		return msg
	})
}

// updateTimerLength is the prompt for a Countdown's length.
func (m Model) updateTimerLength(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		return m, nil
	case "enter":
		minutes, err := m.typedLength()
		if err != nil {
			return m, nil // the prompt says why
		}
		m.endInput()
		return m, m.startSession(m.target, minutes)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// typedLength is the length typed, or the one offered when none is.
func (m Model) typedLength() (int, error) {
	v := strings.TrimSpace(m.input.Value())
	if v == "" {
		return m.opt.Session.CountdownMinutes(), nil
	}
	n, clear, err := parseEstimate(v)
	if err != nil || clear || n < timer.CountdownLeast || n > timer.CountdownMost {
		return 0, fmt.Errorf("a length from %d to %d minutes", timer.CountdownLeast, timer.CountdownMost)
	}
	return n, nil
}

// updateTimer handles the keys of the Focus screen. They are OpenTodo's own,
// and a few for what it has buttons for.
func (m Model) updateTimer(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k, s := m.keys, m.opt.Session
	if !s.Known() && !key.Matches(msg, k.Back, k.Go, k.Quit) && msg.String() != "esc" && msg.String() != "ctrl+c" {
		if msg.String() == "space" || key.Matches(msg, k.Refresh) {
			return m, m.readTimer()
		}
		return m, nil
	}
	st, now := s.State(), s.Now()
	t, ok := m.timerTask()
	switch pressed := msg.String(); {
	case pressed == "esc", pressed == "ctrl+c", key.Matches(msg, k.Back):
		m.closeTimer()
	case pressed == "space":
		switch step := m.timerStep(); {
		case st.Underway():
			return m, m.timerAct(step, func(s *session.Session, ctx context.Context, seen string) (string, error) { return s.Toggle(ctx, seen) })
		case step == stepBreak:
			return m, m.takeBreak()
		case step != "":
			return m, m.startTimer(t)
		}
		return m, m.flash("No task to focus on: "+keyName(k.Timer)+" on a task in a list starts with it", false)
	case pressed == "enter", key.Matches(msg, k.Complete):
		if !ok {
			return m, nil
		}
		if _, busy := m.pending[t.ID]; busy || m.timer.busy {
			return m, nil
		}
		cmd := m.completeByKey([]api.Task{t})
		if m.timer.task == t.ID && m.mode != modeConfirmTooFar { // else the session moves on
			m.timer.task = noTask
			if next := m.nextFocus(t.ID); next != "" {
				m.timer.task = next
			}
		}
		return m, cmd
	case pressed == "b":
		if !st.Underway() && (m.timer.task != "" || !st.CanTakeBreak()) {
			return m, m.flash("A break comes after work: space starts a session", false)
		}
		return m, m.takeBreak()
	case pressed == "s":
		if st.Phase != timer.Work {
			return m, nil
		}
		return m, m.timerAct("stop the timer", func(s *session.Session, ctx context.Context, seen string) (string, error) { return s.Stop(ctx, seen) })
	case pressed == "n":
		next := m.nextFocus(m.timerTaskID())
		if next == "" {
			return m, m.flash("Today's focus has no other task: "+keyName(k.Focus)+" in a list adds one", false)
		}
		if !st.Underway() {
			m.timer.task = next
			return m, nil
		}
		return m, m.timerAct("go to the next task", func(s *session.Session, ctx context.Context, seen string) (string, error) {
			return s.Next(ctx, seen, next)
		})
	case pressed == "+", pressed == "=", pressed == "e":
		if m.timer.task != "" || !st.CanExtend(now) {
			return m, nil
		}
		minutes := moreMinutes[0]
		if pressed == "e" {
			minutes = moreMinutes[1]
		}
		return m, m.timerAct("go on", func(s *session.Session, ctx context.Context, seen string) (string, error) {
			return s.Extend(ctx, seen, minutes)
		})
	case pressed == "m":
		if st.Underway() {
			return m, m.flash("The timer can change once this session is over: s stops it", false)
		}
		return m, m.setTimerPrefs(map[string]any{timer.FieldMode: nextMode(s.Prefs().Mode)})
	case key.Matches(msg, k.Settings):
		return m, m.openTimerSettings()
	case key.Matches(msg, k.Go):
		m.mode = modeGo
		m.ensureVisible()
	case key.Matches(msg, k.Quit):
		m.mode = modeConfirmQuit
		m.ensureVisible()
	case key.Matches(msg, k.Undo):
		return m, m.runUndo()
	case key.Matches(msg, k.Redo):
		return m, m.runRedo()
	case key.Matches(msg, k.Refresh):
		return m, tea.Batch(m.load(), m.timerSync())
	}
	return m, nil
}

func (m *Model) takeBreak() tea.Cmd {
	return m.timerAct("take a break", func(s *session.Session, ctx context.Context, seen string) (string, error) { return s.Break(ctx, seen) })
}

// What space does, as the shortcut bar says it.
const (
	stepStart  = "start"
	stepPause  = "pause"
	stepResume = "resume"
	stepBreak  = "take the break"
	stepNext   = "start the next session"
	stepAgain  = "start another session"
)

// timerStep is what space does now, or "" when there is no task to start on.
func (m Model) timerStep() string {
	st := m.timerSession()
	_, ok := m.timerTask()
	switch {
	case st.Running():
		return stepPause
	case st.Underway():
		return stepResume
	case m.timer.task == "" && st.Phase == timer.Over && st.Ended.Kind == timer.WorkEnded:
		if st.Mode != timer.Countdown {
			return stepBreak
		}
		if ok {
			return stepAgain
		}
	case !ok:
	case m.timer.task == "" && st.Phase == timer.Over:
		return stepNext
	default:
		return stepStart
	}
	return ""
}

// timerDone is what completing the tasks in leaving does to a session on one
// of them. It is worked out now, and done once t is completed.
func (m *Model) timerDone(leaving map[string]bool) func(ctx context.Context) string {
	s, id := m.opt.Session, m.timerTaskID()
	st := m.timerSession()
	if st.None() || !leaving[st.Task] {
		return func(context.Context) string { return "" }
	}
	task, shown := st.Task, m.timer.open && id == st.Task
	next := m.nextFocus(task)
	return func(ctx context.Context) string {
		if _, err := s.TaskDone(ctx, task, next, shown); err != nil {
			return " · its focus session didn't end: " + err.Error()
		}
		return ""
	}
}

// timerTaskGone ends the session when the tasks that just loaded say that its
// task was completed or deleted on another device. A session that otclip
// learned of since they began to load may be on a task that isn't in them.
func (m *Model) timerTaskGone() tea.Cmd {
	s, st := m.opt.Session, m.timerSession()
	if !st.Underway() || st.Rev != m.timer.loadRev || m.timer.busy || m.inflight > 0 {
		return nil
	}
	if _, open := m.timerTask(); open {
		return nil
	}
	next := m.nextFocus(st.Task)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		return timerMsg{err: s.TaskGone(ctx, st.Task, next), ok: "The task in focus is done or deleted, so its session is over"}
	}
}

// timerTick asks to look for changes from other devices in a while.
func (m Model) timerTick() tea.Cmd {
	if m.opt.Session == nil || m.opt.RefreshInterval <= 0 {
		return nil
	}
	return tea.Tick(timerPoll, func(time.Time) tea.Msg { return timerPollMsg{} })
}

// pollTimer looks for them: each time while a session runs or the Focus
// screen is open, else as often as the tasks are refreshed. Until the session
// was asked for once, it isn't read: see session.Known.
func (m *Model) pollTimer() tea.Cmd {
	now := time.Now()
	if m.opt.Session.Reading() { // it was cut short
		return tea.Batch(m.readTimer(), m.timerTick())
	}
	if !m.opt.Session.Known() || m.timer.busy || !m.timer.open && !m.timerSession().Underway() && now.Sub(m.timer.polled) < m.opt.RefreshInterval {
		return m.timerTick()
	}
	m.timer.polled = now
	return tea.Batch(m.timerSync(), m.timerTick())
}

// watchTimer looks at the clock, many times a second: it ends the runs that
// are over, and tells what changed.
func (m *Model) watchTimer() tea.Cmd {
	s := m.opt.Session
	if s == nil {
		return nil
	}
	st, prev := s.State(), m.timer.last
	m.timer.last = st
	if st.Underway() {
		m.timer.task = ""
	}
	var cmds []tea.Cmd
	if st.Due(s.Now()) && !m.timer.ending {
		m.timer.ending = true
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
			defer cancel()
			return timerEndedMsg{s.Tick(ctx)}
		})
	}
	if !st.None() && !prev.None() {
		cmds = append(cmds, m.noticeTimer(prev, st))
	}
	return tea.Batch(cmds...)
}

type timerEndedMsg struct{ err error }

// noticeTimer tells that the session changed by itself from prev to st.
func (m *Model) noticeTimer(prev, st session.State) tea.Cmd {
	s := m.opt.Session
	if st.StoppedElsewhere && !prev.StoppedElsewhere && !m.timer.open {
		return m.flash("Focus is paused: its time was stopped on another device", false)
	}
	end, timed := prev.EndsAt()
	ended := st.Ended.Kind != timer.Completed && st.Ended.RunStarted == prev.Run.Started && st.Ended.At == end
	went := prev.Phase == timer.Break && st.Phase == timer.Work && st.Run.Started == end // on to work by itself
	if !timed || !ended && !went || s.Now()-end > ringLate.Milliseconds() {
		return nil // the user ended it, or it was long ago
	}
	var cmds []tea.Cmd
	if !m.timer.open {
		said := "The break is over"
		if prev.Phase == timer.Work {
			said = "Focus session done"
		}
		switch st.Phase {
		case timer.Break:
			said += ": time for a break"
		case timer.Work:
			said += ": the next session started"
		default:
			said += " · " + keyName(m.keys.GoTimer) + " for the next step"
		}
		cmds = append(cmds, m.flash(said, false))
	}
	// Only the device where the session was last touched rings.
	if p := s.Prefs(); p.Sound && st.Here {
		m.timer.rings = 1
		if p.LongAlert {
			m.timer.rings = longRings
		}
		cmds = append(cmds, m.ring())
	}
	return tea.Batch(cmds...)
}

// ring rings the terminal's bell, and again in a second while there are rings
// left. A key press stops it.
func (m *Model) ring() tea.Cmd {
	if m.timer.rings <= 0 {
		return nil
	}
	m.timer.rings--
	bell := tea.Raw("\a")
	if m.timer.rings == 0 {
		return bell
	}
	return tea.Batch(bell, tea.Tick(time.Second, func(time.Time) tea.Msg { return timerRingMsg{} }))
}

// runClock is the time a run shows: what is left, or for Flowtime what it
// took. A second counts until it is over, so 25 minutes start at 25:00.
func runClock(st session.State, now int64) string {
	if left, ok := st.Left(now); ok {
		return timer.Clock(left + 999*time.Millisecond)
	}
	return timer.Clock(st.Elapsed(now))
}

// timerPill is the session as the header shows it, on every screen but its
// own: the time while one runs or is paused, and for a while that it is over.
func (m Model) timerPill() string {
	if m.timer.reading && !m.timer.open && !m.opt.Session.Known() {
		return sDim.Render(strings.TrimSpace("focus timer " + m.readingPart()))
	}
	st := m.timerSession()
	if st.None() || m.timer.open {
		return ""
	}
	now := m.opt.Session.Now()
	clock := runClock(st, now)
	switch {
	case st.Underway() && !st.Running():
		return sDim.Render("‖ " + clock + " paused")
	case st.Phase == timer.Break:
		return sOK.Render("▸ break " + clock)
	case st.Phase == timer.Work:
		return sPrompt.Render("▸ " + clock)
	case !over(st, now) || st.Ended.Kind == timer.Completed:
		return ""
	case st.Ended.Kind == timer.BreakEnded:
		return sOK.Render("break over")
	}
	return sOK.Render("session done")
}

// taskClock is the mark on the row of the task that the session works on.
func (m Model) taskClock(t api.Task) string {
	st := m.timerSession()
	if st.Phase != timer.Work || st.Task != t.ID {
		return ""
	}
	if !st.Running() {
		return sDim.Render("‖ " + runClock(st, m.opt.Session.Now()))
	}
	return sPrompt.Render("▸ " + runClock(st, m.opt.Session.Now()))
}

// The big digits, five rows high.
var bigDigits = map[rune][5]string{
	'0': {"███", "█ █", "█ █", "█ █", "███"},
	'1': {" █ ", "██ ", " █ ", " █ ", "███"},
	'2': {"███", "  █", "███", "█  ", "███"},
	'3': {"███", "  █", "███", "  █", "███"},
	'4': {"█ █", "█ █", "███", "  █", "  █"},
	'5': {"███", "█  ", "███", "  █", "███"},
	'6': {"███", "█  ", "███", "█ █", "███"},
	'7': {"███", "  █", "  █", "  █", "  █"},
	'8': {"███", "█ █", "███", "█ █", "███"},
	'9': {"███", "█ █", "███", "  █", "███"},
	':': {" ", "█", " ", "█", " "},
}

// bigClock draws a time in big digits, each block two columns wide.
func bigClock(clock string) []string {
	rows := make([]string, 5)
	for i, r := range clock {
		for j, bits := range bigDigits[r] {
			if i > 0 {
				rows[j] += "  "
			}
			rows[j] += strings.NewReplacer("█", "██", " ", "  ").Replace(bits)
		}
	}
	return rows
}

// renderTimer is the Focus screen, height lines in place of the list.
func (m Model) renderTimer(w, height int) string {
	s := m.opt.Session
	st, p, now := s.State(), s.Prefs(), s.Now()
	if !s.Known() {
		return inMiddle(m.timerReading(w), w, height)
	}
	t, ok := m.timerTask()
	idle := !st.Underway() && (m.timer.task != "" || st.None() || st.Phase == timer.Idle)

	// The heading: the task, or what just happened.
	var head []string
	tone, clock, says := cDim, "", ""
	var bar float64 = -1
	place := func(mode timer.Mode, n int) string {
		if mode != timer.Pomodoro {
			return ""
		}
		return fmt.Sprintf(" · %d of %d", min(max(n, 1), p.LongEvery), p.LongEvery)
	}
	switch {
	case idle:
		clock = timer.Clock(time.Duration(p.WorkMinutes) * time.Minute)
		switch p.Mode {
		case timer.Flowtime:
			clock = timer.Clock(0)
		case timer.Countdown:
			clock = timer.Clock(time.Duration(s.CountdownMinutes()) * time.Minute)
		}
		says = session.ModeName(p.Mode) + place(p.Mode, st.Number)
		if !ok {
			clock = ""
			head = append(head, sSelected.Render("No task to focus on"), sDim.Render(keyName(m.keys.Timer)+" on a task in a list starts a session on it"))
		}
	case st.Underway():
		clock = runClock(st, now)
		tone, says = cMagenta, "Work"
		if st.Phase == timer.Break {
			tone, says = cGreen, "Break"
			if st.BreakKind == timer.Long {
				says = "Long break"
			}
		}
		says = session.ModeName(st.Mode) + " · " + says
		if st.Phase == timer.Work {
			says += place(st.Mode, st.Number)
		}
		left, timed := st.Left(now)
		if timed {
			bar = 1 - float64(left)/float64(st.Run.Length)
		}
		switch {
		case st.StoppedElsewhere:
			tone = cDim
			says += " · paused: its time was stopped on another device"
		case !st.Running():
			tone = cDim
			says += " · paused"
		case timed:
			says += " · until " + time.Now().Add(left).Format("15:04")
		}
	default:
		tone = cGreen
		switch e := st.Ended; e.Kind {
		case timer.WorkEnded:
			clock = timer.Clock(e.Worked)
			says = "Session done"
			if e.NextBreak == timer.Long {
				says += " · a long break is next"
			}
		case timer.BreakEnded:
			says = "The break is over" + place(st.Mode, st.Number)
		case timer.Completed:
			said := "Completed " + m.taskName(e.Task)
			if e.Elsewhere {
				said = m.taskName(e.Task) + " is done or deleted"
			}
			head = append(head, sOK.Render("✓ ")+said, "")
			if e.Task == st.Task || !ok {
				head = append(head, sSelected.Render("Today's focus is done"))
				ok = false
			}
		}
	}
	if ok {
		if name := m.projectName(t.ProjectID); name != "Inbox" {
			head = append(head, sProject.Render(name))
		}
		head = append(head, sSelected.Render(ansi.Truncate(t.Title, w, "…")))
		for _, sub := range agenda.Children(m.snap.Tasks, t.ID) {
			if sub.CompletedAt == nil {
				pr := m.progress[t.ID]
				head = append(head, sDim.Render(fmt.Sprintf("%d/%d  ", pr.Done, pr.Total))+ansi.Truncate(sub.Title, max(8, w-10), "…"))
				break
			}
		}
	} else if st.Underway() {
		head = append(head, sDim.Render(m.taskName(st.Task)))
	}

	lines := append(head, "")
	style := lipgloss.NewStyle().Foreground(tone).Bold(true)
	if clock != "" {
		if big := bigClock(clock); height >= len(lines)+len(big)+6 && lipgloss.Width(big[0]) <= w {
			for _, row := range big {
				lines = append(lines, style.Render(row))
			}
		} else {
			lines = append(lines, style.Render(clock))
		}
		lines = append(lines, "")
	}
	if bar >= 0 {
		lines = append(lines, timerBar(bar, min(w, 44), tone), "")
	}
	if says != "" {
		lines = append(lines, says)
	}
	if total := m.timer.worked.Total(now); total >= time.Minute {
		lines = append(lines, sDim.Render(formatMinutes(int(total/time.Minute))+" worked in focus today"))
	}
	if m.timer.failed != "" {
		lines = append(lines, "", sErr.Render("✗  ")+ansi.Truncate(m.timer.failed, max(8, w-3), "…"))
	}

	return inMiddle(lines, w, height)
}

// timerReading is what the Focus screen shows the first time, until it knows
// the session.
func (m Model) timerReading(w int) []string {
	lines := []string{sSelected.Render("Getting the focus timer ready")}
	if t, ok := m.byID[m.timer.start]; ok {
		lines = append(lines, ansi.Truncate("Your session on "+quote(t)+" starts right after", w, "…"))
	}
	part, _ := m.opt.Session.Progress()
	lines = append(lines, "", timerBar(part, min(w, 44), cMagenta), "", strings.TrimSpace(m.spin.View()+" "+m.readingPart()), "")
	if !m.timer.reading {
		lines = lines[:len(lines)-2]
		if m.timer.failed != "" {
			lines = append(lines, strings.Split(ansi.Wrap(sErr.Render("✗  ")+m.timer.failed, max(8, w), ""), "\n")...)
		}
		return lines
	}
	about := "Just this once, otclip reads through your OpenTodo history to find your session and settings. " +
		"You can go back to your list meanwhile, or even quit: it goes on from there."
	for _, l := range strings.Split(ansi.Wrap(about, min(w, 60), ""), "\n") {
		lines = append(lines, sDim.Render(l))
	}
	return lines
}

// inMiddle sets lines in the middle of the screen, a little above it.
func inMiddle(lines []string, w, height int) string {
	for i, l := range lines {
		lines[i] = strings.Repeat(" ", max(0, (w-lipgloss.Width(l))/2)) + l
	}
	above := max(0, (height-len(lines))/3)
	lines = append(make([]string, above), lines...)
	if len(lines) > height {
		lines = lines[:height]
	}
	return padLines(strings.Join(lines, "\n"), height)
}

// timerBar is a bar of width w with part of it (0 to 1) done.
func timerBar(part float64, w int, tone color.Color) string {
	n := min(w, max(0, int(part*float64(w)+0.5)))
	return lipgloss.NewStyle().Foreground(tone).Render(strings.Repeat("━", n)) + sDim.Render(strings.Repeat("─", w-n))
}

// timerHints is the Focus screen's shortcut bar: the keys that do something
// now.
func (m Model) timerHints() []string {
	k, st := m.keys, m.timerSession()
	if !m.opt.Session.Known() {
		hints := []string{keyHint("esc", "back to your list")}
		if !m.timer.reading {
			hints = append([]string{keyHint("space", "try again")}, hints...)
		}
		return hints
	}
	_, ok := m.timerTask()
	own := m.timer.task == "" // the session's task is shown
	var hints []string
	if step := m.timerStep(); step != "" {
		hints = append(hints, keyHint("space", step))
	}
	if own && st.CanExtend(m.opt.Session.Now()) {
		hints = append(hints, keyHint("+", fmt.Sprintf("%d more minutes", moreMinutes[0])), keyHint("e", fmt.Sprintf("%d more", moreMinutes[1])))
	}
	if ok {
		hints = append(hints, keyHint("enter", "complete"))
	}
	if st.Underway() {
		does := "take a break"
		if st.Phase == timer.Break {
			does = "end the break"
		}
		hints = append(hints, keyHint("b", does))
	} else if own && st.CanTakeBreak() && m.timerStep() != stepBreak {
		hints = append(hints, keyHint("b", "take a break"))
	}
	if st.Phase == timer.Work {
		hints = append(hints, keyHint("s", "stop"))
	}
	if m.nextFocus(m.timerTaskID()) != "" {
		hints = append(hints, keyHint("n", "next in focus"))
	}
	if !st.Underway() {
		hints = append(hints, keyHint("m", "change the timer"))
	}
	if keys := k.Settings.Help().Key; keys != "" {
		hints = append(hints, keyHints(keys, "timer settings"))
	}
	if len(m.undo) > 0 && k.Undo.Help().Key != "" {
		hints = append(hints, keyHints(shortKeys(k.Undo.Help().Key), "undo"))
	}
	back := "back"
	if st.Underway() {
		back = "back, and it goes on"
	}
	return append(hints, keyHint("esc", back))
}

// renderTimerLength is the prompt for a Countdown's length, and how what is
// typed reads.
func (m Model) renderTimerLength() (top, bottom string) {
	top = sPrompt.Render("How long, on "+quote(m.target)+"?  ") + m.input.View()
	if n, err := m.typedLength(); err != nil {
		top += "\n" + sDim.Render("→ "+err.Error())
	} else {
		top += "\n" + sDim.Render("→ ") + formatMinutes(n)
	}
	var presets []string
	for _, n := range m.opt.Session.Prefs().Presets {
		presets = append(presets, fmt.Sprint(n))
	}
	return top, keyHint("enter", "start") + "   " + keyHint("esc", "cancel") + sDim.Render("    minutes or hours, such as "+strings.Join(presets, ", ")+" or 1h30")
}
