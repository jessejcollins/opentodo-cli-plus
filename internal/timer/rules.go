package timer

import "time"

// Start begins work on task now, from zero, with the timer of the settings.
// countdown is the length of a countdown in minutes.
func (s Session) Start(now int64, task string, set Settings, countdown int) Session {
	var length time.Duration
	switch set.Mode {
	case Pomodoro:
		length = minutes(set.WorkMinutes)
	case Countdown:
		length = minutes(countdown)
	}
	return s.startWork(now, task, set.Mode, length)
}

// Pause stops the clock of the work or the break.
func (s Session) Pause(now int64) Session {
	if !s.Running() {
		return s
	}
	s.Run.Counted, s.Run.Since = s.Elapsed(now), 0
	s.Entry = ""
	return s
}

// PauseElsewhere pauses work whose time entry was stopped on another device.
func (s Session) PauseElsewhere(now int64) Session {
	if !s.Working() {
		return s
	}
	s = s.Pause(now)
	s.StoppedElsewhere = true
	return s
}

// Resume lets the clock of what is paused run again.
func (s Session) Resume(now int64) Session {
	if !s.Underway() || s.Running() {
		return s
	}
	s.Run.Since = now
	s.StoppedElsewhere = false
	return s
}

// Stop ends the work before its time.
func (s Session) Stop(now int64) Session {
	if s.Phase != Work {
		return s
	}
	return s.over(s.workUntil(now))
}

// TakeBreak starts a break, which ends the work under way.
func (s Session) TakeBreak(now int64, set Settings) Session {
	if !s.CanTakeBreak() {
		return s
	}
	kind := s.nextBreak(set)
	var cut Ended
	if s.Phase == Work {
		cut = s.workUntil(now)
	} else if s.Ended.NextBreak != "" {
		kind = s.Ended.NextBreak
	}
	return s.startBreak(now, kind, set.breakLength(s.Mode, kind, s.Elapsed(now)), cut)
}

// EndBreak ends a break before its time.
func (s Session) EndBreak(now int64) Session {
	if s.Phase != Break {
		return s
	}
	return s.over(Ended{Kind: BreakEnded, At: now, RunStarted: s.Run.Started})
}

// Complete ends whatever is under way because the task was completed, here or
// on another device, and brings up the next task, if there is one. The number
// in the cycle stays: a break that this cuts short doesn't count.
func (s Session) Complete(now int64, next string, elsewhere bool) Session {
	if s.None() {
		return s
	}
	e := Ended{Kind: Completed, At: now, RunStarted: s.Run.Started, Task: s.Task, Elsewhere: elsewhere}
	if s.Phase == Work {
		e.Worked = s.Elapsed(now)
	}
	number := s.Number
	s = s.over(e)
	s.Number, s.Run.Length = number, 0
	if next != "" {
		s.Task = next
	}
	return s
}

// Extend goes on for some more minutes with work that just ended, in place of
// the break that started by itself after it.
func (s Session) Extend(now int64, more int) Session {
	if more < 1 || !s.CanExtend(now) {
		return s
	}
	number := s.Number
	s = s.startWork(now, s.Task, s.Mode, minutes(more))
	s.Number = number // the break didn't end, it never was
	return s
}

// Move turns to another task. Flowtime work goes on there as one session, or
// stays paused; anything else is left, and the new task waits for its start.
func (s Session) Move(now int64, task string) Session {
	if s.None() || task == "" || task == s.Task {
		return s
	}
	if s.CarriesOn() {
		if s.Running() {
			s = s.Pause(now).Resume(now) // a new stretch, for the new task
		}
		s.Task, s.StoppedElsewhere = task, false
		return s
	}
	return Session{Rev: s.Rev, Task: task, Mode: s.Mode, Phase: Idle, Number: s.Number, Run: Run{Started: now}}
}

// Advance takes a session whose run has reached its end to what follows, as of
// the moment that the run was due to end, and reports false when none has.
// What follows may be over by now as well: call it until it reports false.
func (s Session) Advance(now int64, set Settings) (Session, bool) {
	end, ok := s.EndsAt()
	if !ok || now < end {
		return s, false
	}
	if s.Phase == Break {
		if s.Mode == Pomodoro && set.AutoWork && between(end, now) <= startWithin {
			return s.startWork(end, s.Task, s.Mode, minutes(set.WorkMinutes)), true
		}
		return s.EndBreak(end), true
	}
	e := s.workUntil(end)
	if s.Mode != Pomodoro {
		return s.over(e), true
	}
	e.NextBreak = s.nextBreak(set)
	if !set.AutoBreaks {
		return s.over(e), true
	}
	e.Auto = true
	return s.startBreak(end, e.NextBreak, set.breakLength(s.Mode, e.NextBreak, e.Worked), e), true
}

// startWork is the session with a new run of work.
func (s Session) startWork(at int64, task string, mode Mode, length time.Duration) Session {
	return Session{Rev: s.Rev, Task: task, Mode: mode, Phase: Work, Number: s.nextNumber(),
		Run: Run{Started: at, Since: at, Length: length}}
}

// startBreak is the session on a break, with a note of the work before it.
func (s Session) startBreak(at int64, kind BreakKind, length time.Duration, before Ended) Session {
	return Session{Rev: s.Rev, Task: s.Task, Mode: s.Mode, Phase: Break, Number: s.Number,
		Run: Run{Started: at, Since: at, Length: length}, BreakKind: kind, Ended: before}
}

// over is the session with its run ended as e says.
func (s Session) over(e Ended) Session {
	return Session{Rev: s.Rev, Task: s.Task, Mode: s.Mode, Phase: Over, Number: s.nextNumber(),
		Run: Run{Started: s.Run.Started, Counted: e.Worked, Length: s.Run.Length}, Ended: e}
}

// workUntil is a note of the work under way, ending at the given moment.
func (s Session) workUntil(at int64) Ended {
	return Ended{Kind: WorkEnded, Worked: s.Elapsed(at), At: at, RunStarted: s.Run.Started}
}

// nextNumber is the number in the cycle once the run under way is over. Only a
// break moves it: a short one to the next number, a long one back to the first.
func (s Session) nextNumber() int {
	switch {
	case s.Phase != Break:
		return max(1, s.Number)
	case s.BreakKind == Long:
		return 1
	}
	return s.Number + 1
}

// nextBreak is the kind of break that the cycle has after this work.
func (s Session) nextBreak(set Settings) BreakKind {
	if s.Mode == Pomodoro && s.Number >= set.LongEvery {
		return Long
	}
	return Short
}
