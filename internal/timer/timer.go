// Package timer holds the rules of a focus session: work on one task with a
// timer, and the breaks in between. It has no clock, network or files of its
// own, so what needs the time takes it as now.
//
// Moments are Unix milliseconds on the server's clock, which is what the
// user's devices have in common. Lengths are time.Durations.
package timer

import (
	"fmt"
	"slices"
	"time"
)

// Mode is one of the three timers.
type Mode string

const (
	Pomodoro  Mode = "pomodoro"  // work for a set time, with short and long breaks
	Flowtime  Mode = "flowtime"  // work without an end, and a break to match
	Countdown Mode = "countdown" // work for a length chosen at the start
)

// Phase is what a session is doing.
type Phase string

const (
	None  Phase = "" // there is no session
	Idle  Phase = "idle"
	Work  Phase = "work"
	Break Phase = "break"
	Over  Phase = "done"
)

// BreakKind tells the two breaks of a pomodoro cycle apart. The other timers
// only have short ones.
type BreakKind string

const (
	Short BreakKind = "short"
	Long  BreakKind = "long"
)

// EndKind is what brought a run to its end.
type EndKind string

const (
	WorkEnded  EndKind = "work"
	BreakEnded EndKind = "break"
	Completed  EndKind = "complete" // the task was completed
)

const (
	// extendWithin is how long after its end a run can still be extended.
	extendWithin = 10 * time.Minute
	// startWithin is how late work may still start by itself: when nobody
	// noticed for longer, nobody was there to work.
	startWithin = 2 * time.Minute
	// longest keeps sums of lengths from overflowing, whatever a record says.
	longest = 100 * 365 * 24 * time.Hour
)

// Session is a focus session as of the last thing that happened to it. How it
// stands at a given moment follows from that and the time. The zero Session is
// no session.
//
// The methods that change a session return the changed one. Where one doesn't
// apply it returns the session as it is, so comparing the two tells. They take
// a session whose runs that are over were settled first, with Advance.
type Session struct {
	Rev    string // names the write that made it, and stays until the next
	Task   string
	Mode   Mode
	Phase  Phase
	Number int // in the pomodoro cycle, from 1

	// Run is the work or the break under way. Once the session is over it is
	// the run that ended, with the time worked as Counted.
	Run       Run
	BreakKind BreakKind // during a break
	Entry     string    // the time entry that runs for this stretch of work

	// Ended is how the last run ended. During a break it is the work that the
	// break cut short or followed by itself, if any.
	Ended Ended

	// StoppedElsewhere is set while work is paused because its time entry was
	// stopped on another device. The devices don't share it.
	StoppedElsewhere bool
}

// Run is a stretch of work or a break, with its pauses.
type Run struct {
	Started int64         // when it began
	Since   int64         // since when its clock runs, 0 while it doesn't
	Counted time.Duration // what it had counted by then
	Length  time.Duration // how long it is to last, 0 for no end
}

// Ended is how a run ended. The zero Ended is none.
type Ended struct {
	Kind       EndKind
	Worked     time.Duration // 0 unless it was work
	At         int64
	RunStarted int64
	NextBreak  BreakKind // after a pomodoro that reached its end
	Auto       bool      // the break after it started by itself
	Task       string    // the completed task
	Elsewhere  bool      // the task was completed on another device
}

// None reports whether there is no session.
func (s Session) None() bool { return s.Phase == None }

// Underway reports whether there is work or a break that isn't over, running
// or paused.
func (s Session) Underway() bool { return s.Phase == Work || s.Phase == Break }

// Running reports whether the clock of the work or the break runs.
func (s Session) Running() bool { return s.Underway() && s.Run.Since != 0 }

// Working reports whether work runs, which is when time is logged.
func (s Session) Working() bool { return s.Phase == Work && s.Running() }

// Elapsed is the time the run took so far, without its pauses. Once the
// session is over it is the time worked.
func (s Session) Elapsed(now int64) time.Duration {
	if !s.Running() {
		return s.Run.Counted
	}
	return s.Run.Counted + between(s.Run.Since, now)
}

// Left is the time until the run ends, or false when it has no end or nothing
// is under way.
func (s Session) Left(now int64) (time.Duration, bool) {
	if !s.Underway() || s.Run.Length == 0 {
		return 0, false
	}
	return max(0, s.Run.Length-s.Elapsed(now)), true
}

// EndsAt is when the run will end or was due to, or false when it is paused or
// has no end.
func (s Session) EndsAt() (int64, bool) {
	if !s.Running() || s.Run.Length == 0 {
		return 0, false
	}
	return s.Run.Since + max(0, s.Run.Length-s.Run.Counted).Milliseconds(), true
}

// Due reports whether the run has reached its end, so that Advance has
// something to do.
func (s Session) Due(now int64) bool {
	end, ok := s.EndsAt()
	return ok && now >= end
}

// CanTakeBreak reports whether a break can start: during work, or after it.
func (s Session) CanTakeBreak() bool {
	return s.Phase == Work ||
		s.Phase == Over && (s.Ended.Kind == WorkEnded || s.Ended.Kind == Completed && s.Ended.Worked > 0)
}

// CanEndBreak reports whether there is a break to end.
func (s Session) CanEndBreak() bool { return s.Phase == Break }

// CanExtend reports whether the work that just ended can go on for some more
// minutes. A break that the user chose settles that it can't.
func (s Session) CanExtend(now int64) bool {
	return (s.Phase == Over || s.Phase == Break && s.Ended.Auto) &&
		s.Ended.Kind == WorkEnded && s.Mode != Flowtime &&
		between(s.Ended.At, now) < extendWithin
}

// CarriesOn reports whether moving to another task keeps the session going, as
// it does for flowtime work.
func (s Session) CarriesOn() bool { return s.Phase == Work && s.Mode == Flowtime }

// ReplacedAt is when the work that ran in s stopped, now that another device's
// session has taken its place: the time entry of that work ends then.
func (s Session) ReplacedAt(by Session, now int64) int64 {
	at := by.Run.Started
	switch {
	case by.Ended.Kind != "" && by.Ended.RunStarted == s.Run.Started:
		at = by.Ended.At
	case by.Phase == Work && by.Run.Started == s.Run.Started:
		// The same run, paused there: what it counted since tells when.
		at = s.Run.Since + (by.Run.Counted - s.Run.Counted).Milliseconds()
		if by.Running() {
			at = min(at, by.Run.Since)
		}
	}
	if at < s.Run.Since {
		return now
	}
	return at
}

// NextTask is the first open task after current among today's focus, going
// around to its start, or "" when there is no other. When current isn't in the
// focus, the search begins at the start.
func NextTask(focus []string, current string, open func(id string) bool) string {
	after := slices.Index(focus, current) + 1
	for _, id := range slices.Concat(focus[after:], focus[:after]) {
		if id != current && open(id) {
			return id
		}
	}
	return ""
}

// Clock writes a length of time as a timer shows it: 24:59, or 1:05:00 from an
// hour.
func Clock(d time.Duration) string {
	sec := int64(max(0, d) / time.Second)
	h, m, sec := sec/3600, sec/60%60, sec%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// between is the time from one moment to a later one, and 0 when the clocks of
// two devices put them the other way around.
func between(from, to int64) time.Duration { return length(to - from) }

// length converts milliseconds, within what can be calculated with.
func length(ms int64) time.Duration {
	return time.Duration(min(max(ms, 0), longest.Milliseconds())) * time.Millisecond
}

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }
