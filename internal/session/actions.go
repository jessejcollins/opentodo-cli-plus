package session

import (
	"context"
	"slices"

	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// Replaced is a session that Start ended to work on another task, so that
// Restore can bring it back.
type Replaced struct {
	was timer.Session // paused at that moment
	ran bool
}

// TaskID is the task of the replaced session.
func (r *Replaced) TaskID() string { return r.was.Task }

// Start begins work on a task, with the timer of the settings. A countdown
// lasts the given minutes, or as long as the last one when they are 0. What
// was under way on another task is returned; flowtime work goes on with the
// new task. Work on the task that is already under way just continues.
//
// seen is the Rev of the session that the user was looking at, here and below.
func (s *Session) Start(ctx context.Context, seen, taskID string, minutes int) (*Replaced, string, error) {
	s.busy.Lock()
	defer s.busy.Unlock()
	if err := s.refresh(ctx); err != nil {
		return nil, "", err
	}
	cur, now := s.st.Session, s.Now()
	if cur.Underway() && !s.isCurrent(seen) {
		return nil, "", ErrMoved
	}
	if taskID == "" || cur.Phase == timer.Work && cur.Task == taskID {
		return nil, "", nil
	}
	countdown := s.CountdownMinutes()
	if minutes != 0 {
		countdown = min(max(minutes, timer.CountdownLeast), timer.CountdownMost)
	}
	next := cur.Start(now, taskID, s.set, countdown)
	if cur.CarriesOn() {
		next = cur.Move(now, taskID).Resume(now)
	}
	note, err := s.commit(ctx, next, now)
	if err != nil {
		return nil, "", err
	}
	if next.Mode == timer.Countdown && minutes != 0 {
		_ = s.reader.SetLocal(localCountdown, countdown) // only what is offered next time
	}
	if cur.Underway() && cur.Task != taskID {
		return &Replaced{was: cur.Pause(now), ran: cur.Running()}, note, nil
	}
	return nil, note, nil
}

// Toggle pauses the work or the break, or lets it go on.
func (s *Session) Toggle(ctx context.Context, seen string) (note string, err error) {
	return s.act(ctx, seen, func(cur timer.Session, now int64) timer.Session {
		if cur.Running() {
			return cur.Pause(now)
		}
		return cur.Resume(now)
	})
}

// Break starts a break, or ends the one under way.
func (s *Session) Break(ctx context.Context, seen string) (note string, err error) {
	// A run can end by itself just as the key is pressed. Which of the two the
	// user meant is decided by what they saw, so that asking for a break
	// doesn't end the one that began in that moment.
	ending := s.State().CanEndBreak()
	return s.act(ctx, seen, func(cur timer.Session, now int64) timer.Session {
		if ending {
			return cur.EndBreak(now)
		}
		return cur.TakeBreak(now, s.set)
	})
}

// Stop ends the work before its time.
func (s *Session) Stop(ctx context.Context, seen string) (note string, err error) {
	return s.act(ctx, seen, timer.Session.Stop)
}

// Extend goes on for some more minutes with work that just ended.
func (s *Session) Extend(ctx context.Context, seen string, minutes int) (note string, err error) {
	return s.act(ctx, seen, func(cur timer.Session, now int64) timer.Session {
		return cur.Extend(now, minutes)
	})
}

// Next turns to another task: flowtime work goes on there, and anything else
// is left for a session that waits for its start.
func (s *Session) Next(ctx context.Context, seen, taskID string) (note string, err error) {
	return s.act(ctx, seen, func(cur timer.Session, now int64) timer.Session {
		return cur.Move(now, taskID)
	})
}

// Restore brings back a session that Start replaced, with the time it had, and
// ends the one under way.
func (s *Session) Restore(ctx context.Context, r *Replaced) error {
	if r == nil {
		return nil
	}
	s.busy.Lock()
	defer s.busy.Unlock()
	if err := s.refresh(ctx); err != nil {
		return err
	}
	if s.st.Underway() && !s.st.Here {
		return ErrMoved // another device has started something since
	}
	now := s.Now()
	next := r.was
	if r.ran {
		next = next.Resume(now)
	}
	_, err := s.commit(ctx, next, now)
	return err
}

// TaskDone ends the session on a task that the user completed here, and brings
// up the next task, if there is one; flowtime work goes on there. shown says
// that the user sees the session, so that this also goes for one whose work or
// break is over.
func (s *Session) TaskDone(ctx context.Context, taskID, next string, shown bool) (note string, err error) {
	concerned := func() bool {
		st := s.State()
		return st.Task == taskID &&
			(st.Underway() || shown && st.Phase == timer.Over && st.Ended.Kind != timer.Completed)
	}
	if !concerned() {
		return "", nil
	}
	s.busy.Lock()
	defer s.busy.Unlock()
	if err := s.refresh(ctx); err != nil {
		return "", err
	}
	if !concerned() {
		return "", nil
	}
	now := s.Now()
	if s.st.CarriesOn() && next != "" && next != taskID {
		return s.commit(ctx, s.st.Move(now, next), now)
	}
	return s.commit(ctx, s.st.Complete(now, next, false), now)
}

// TaskGone ends the session under way on a task that was completed or deleted
// on another device. Every device finds that out by itself, so this isn't
// written.
func (s *Session) TaskGone(ctx context.Context, taskID, next string) error {
	concerned := func() bool {
		st := s.State()
		return st.Task == taskID && st.Underway()
	}
	if !concerned() {
		return nil
	}
	s.busy.Lock()
	defer s.busy.Unlock()
	err := s.refresh(ctx)
	if !concerned() {
		return err
	}
	now := s.Now()
	s.leave(now)
	s.hold(s.st.Complete(now, next, true))
	if err != nil {
		return err
	}
	return s.deliver(ctx)
}

// act does something to the session that the user saw, once it is up to date.
// Nothing happens when that doesn't apply to it.
func (s *Session) act(ctx context.Context, seen string, do func(cur timer.Session, now int64) timer.Session) (note string, err error) {
	s.busy.Lock()
	defer s.busy.Unlock()
	if err := s.refresh(ctx); err != nil {
		return "", err
	}
	if !s.isCurrent(seen) {
		return "", ErrMoved
	}
	cur, now := s.st.Session, s.Now()
	next := do(cur, now)
	if next == cur {
		return "", nil
	}
	return s.commit(ctx, next, now)
}

// isCurrent reports whether seen names the session as it is now, or as it was
// before this program itself wrote it again.
func (s *Session) isCurrent(seen string) bool {
	return seen == s.st.Rev || slices.Contains(s.earlier, seen)
}
