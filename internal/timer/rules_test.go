package timer

import (
	"slices"
	"testing"
	"time"
)

const (
	t0     = int64(1_800_000_000_000)
	minute = int64(60_000)
)

// settings are the defaults, changed by the given functions.
func settings(change ...func(*Settings)) Settings {
	set := DefaultSettings()
	for _, c := range change {
		c(&set)
	}
	return set
}

func mode(m Mode) func(*Settings) { return func(s *Settings) { s.Mode = m } }
func autoBreaks(s *Settings)      { s.AutoBreaks = true }
func autoWork(s *Settings)        { s.AutoWork = true }

// start is new work at t0; a countdown lasts 40 minutes.
func start(set Settings) Session { return Session{Rev: "r"}.Start(t0, "a", set, 40) }

// settled takes s through everything that is over by now.
func settled(s Session, now int64, set Settings) Session {
	for ok := true; ok; {
		s, ok = s.Advance(now, set)
	}
	return s
}

func same(t *testing.T, what string, got, want Session) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got %+v\nwant %+v", what, got, want)
	}
}

func TestStartTakesTheTimerOfTheSettings(t *testing.T) {
	for m, length := range map[Mode]time.Duration{Pomodoro: 25 * time.Minute, Flowtime: 0, Countdown: 40 * time.Minute} {
		same(t, string(m), start(settings(mode(m))),
			Session{Rev: "r", Task: "a", Mode: m, Phase: Work, Number: 1, Run: Run{Started: t0, Since: t0, Length: length}})
	}
}

func TestPausesDoNotCount(t *testing.T) {
	s := start(settings())
	s = s.Pause(t0 + 10*minute)
	if s.Running() || !s.Underway() || s.Elapsed(t0+60*minute) != 10*time.Minute {
		t.Errorf("paused: %+v", s)
	}
	if _, ok := s.EndsAt(); ok || s.Due(t0+60*minute) {
		t.Error("a paused run has no end")
	}
	same(t, "paused twice", s.Pause(t0+20*minute), s)
	s = s.Resume(t0 + 60*minute)
	same(t, "resumed twice", s.Resume(t0+61*minute), s)
	if end, _ := s.EndsAt(); end != t0+75*minute {
		t.Errorf("ends %d minutes in, want 75", (end-t0)/minute)
	}
	if left, ok := s.Left(t0 + 70*minute); !ok || left != 5*time.Minute || s.Elapsed(t0+70*minute) != 20*time.Minute {
		t.Errorf("left %v", left)
	}
	if left, _ := s.Left(t0 + 99*minute); left != 0 {
		t.Errorf("left %v, past the end", left)
	}
}

func TestWorkEndsOnTimeHoweverLateItIsNoticed(t *testing.T) {
	set := settings()
	s := start(set)
	if _, ok := s.Advance(t0+25*minute-1, set); ok {
		t.Error("over too early")
	}
	for _, late := range []int64{0, 10 * minute} {
		got, ok := s.Advance(t0+25*minute+late, set)
		if !ok {
			t.Fatal("not over")
		}
		same(t, "over", got, Session{Rev: "r", Task: "a", Mode: Pomodoro, Phase: Over, Number: 1,
			Run:   Run{Started: t0, Counted: 25 * time.Minute, Length: 25 * time.Minute},
			Ended: Ended{Kind: WorkEnded, Worked: 25 * time.Minute, At: t0 + 25*minute, RunStarted: t0, NextBreak: Short}})
	}
	set = settings(mode(Countdown), autoBreaks)
	if got := settled(start(set), t0+50*minute, set); got.Phase != Over || got.Ended.NextBreak != "" || got.Ended.At != t0+40*minute {
		t.Errorf("a countdown notes no next break and starts none: %+v", got)
	}
	set = settings(mode(Flowtime))
	if got := settled(start(set), t0+900*minute, set); !got.Working() {
		t.Errorf("flowtime has no end: %+v", got)
	}
}

func TestCycle(t *testing.T) {
	set, s, now := settings(), Session{}, t0
	var numbers []int
	var kinds []BreakKind
	for range 5 {
		s = s.Start(now, "a", set, 0)
		numbers = append(numbers, s.Number)
		now += 25 * minute
		s = settled(s, now, set).TakeBreak(now, set)
		kinds = append(kinds, s.BreakKind)
		now += minute
		s = s.EndBreak(now)
	}
	if !slices.Equal(numbers, []int{1, 2, 3, 4, 1}) || !slices.Equal(kinds, []BreakKind{Short, Short, Short, Long, Short}) {
		t.Errorf("numbers %v, breaks %v", numbers, kinds)
	}

	// Only the end of a break moves the number.
	stopped := start(set).Stop(t0 + minute)
	if n := stopped.Start(t0+2*minute, "a", set, 0).Number; n != 1 {
		t.Errorf("after work without a break: %d", n)
	}
	onBreak := stopped.TakeBreak(t0+2*minute, set)
	for what, s := range map[string]Session{
		"its own end": settled(onBreak, t0+90*minute, set),
		"by hand":     onBreak.EndBreak(t0 + 3*minute),
		"new work":    onBreak.Start(t0+3*minute, "b", set, 0),
	} {
		if s.Number != 2 {
			t.Errorf("%s: number %d, want 2", what, s.Number)
		}
	}
	if n := onBreak.Move(t0+3*minute, "b").Number; n != 1 {
		t.Errorf("a break that is left moves the number to %d", n)
	}
	if n := onBreak.Complete(t0+3*minute, "b", true).Number; n != 1 {
		t.Errorf("completing the task in a break moves the number to %d", n)
	}
	// Past the number, when the setting was lowered meanwhile.
	s = start(set)
	s.Number = 7
	if got := s.TakeBreak(t0+minute, set); got.BreakKind != Long || got.Run.Length != 15*time.Minute {
		t.Errorf("break after number 7: %+v", got)
	}
}

func TestWhatStartsByItself(t *testing.T) {
	set := settings(autoBreaks)
	s := settled(start(set), t0+26*minute, set)
	worked := Ended{Kind: WorkEnded, Worked: 25 * time.Minute, At: t0 + 25*minute, RunStarted: t0, NextBreak: Short, Auto: true}
	same(t, "break", s, Session{Rev: "r", Task: "a", Mode: Pomodoro, Phase: Break, Number: 1, BreakKind: Short,
		Run: Run{Started: t0 + 25*minute, Since: t0 + 25*minute, Length: 5 * time.Minute}, Ended: worked})
	if got := settled(s, t0+31*minute, set); got.Phase != Over || got.Ended.Kind != BreakEnded || got.Ended.At != t0+30*minute || got.Number != 2 {
		t.Errorf("after the break: %+v", got)
	}

	set = settings(autoBreaks, autoWork)
	same(t, "work", settled(s, t0+32*minute, set), Session{Rev: "r", Task: "a", Mode: Pomodoro, Phase: Work, Number: 2,
		Run: Run{Started: t0 + 30*minute, Since: t0 + 30*minute, Length: 25 * time.Minute}})
	if got := settled(s, t0+32*minute+1, set); got.Phase != Over || got.Ended.Kind != BreakEnded {
		t.Errorf("nobody was there to work: %+v", got)
	}
	if got := s.EndBreak(t0 + 26*minute); got.Phase != Over {
		t.Errorf("a break ended by hand starts nothing: %+v", got)
	}
	set.Mode = Countdown
	flow := start(set).TakeBreak(t0+minute, set)
	if got := settled(flow, t0+6*minute, set); got.Phase != Over {
		t.Errorf("only a pomodoro starts by itself: %+v", got)
	}
}

func TestStop(t *testing.T) {
	s := start(settings()).Pause(t0 + 10*minute)
	got := s.Stop(t0 + 12*minute)
	if want := (Ended{Kind: WorkEnded, Worked: 10 * time.Minute, At: t0 + 12*minute, RunStarted: t0}); got.Phase != Over || got.Ended != want {
		t.Errorf("stopped: %+v", got)
	}
	if got.Elapsed(t0+99*minute) != 10*time.Minute {
		t.Errorf("worked %v", got.Elapsed(t0+99*minute))
	}
	same(t, "stopped twice", got.Stop(t0+13*minute), got)
	same(t, "no session", Session{}.Stop(t0), Session{})
}

func TestTakeBreak(t *testing.T) {
	set := settings()
	cut := start(set).TakeBreak(t0+7*minute, set)
	if want := (Ended{Kind: WorkEnded, Worked: 7 * time.Minute, At: t0 + 7*minute, RunStarted: t0}); cut.Ended != want || cut.Phase != Break {
		t.Errorf("a break that cuts work short: %+v", cut)
	}
	same(t, "a second break", cut.TakeBreak(t0+8*minute, set), cut)

	over := settled(start(set), t0+25*minute, set)
	over.Ended.NextBreak = Long
	if got := over.TakeBreak(t0+26*minute, set); got.BreakKind != Long || got.Ended != (Ended{}) || got.Run.Started != t0+26*minute {
		t.Errorf("the break that was noted: %+v", got)
	}
	if !start(set).Complete(t0+minute, "b", false).CanTakeBreak() {
		t.Error("completing a task is work that is over")
	}
	for what, s := range map[string]Session{
		"no session":            {},
		"waiting":               start(set).Move(t0, "b"),
		"after a break":         cut.EndBreak(t0 + 8*minute),
		"completed in a break":  cut.Complete(t0+8*minute, "", false),
		"completed after break": cut.EndBreak(t0+8*minute).Complete(t0+9*minute, "", false),
	} {
		if s.CanTakeBreak() || s.TakeBreak(t0+30*minute, set) != s {
			t.Errorf("%s: a break can start", what)
		}
	}
}

func TestFlowtimeBreakFollowsTheWork(t *testing.T) {
	set := settings(mode(Flowtime)) // a minute for 5
	for _, c := range []struct {
		worked int64 // ms
		want   time.Duration
	}{
		{0, 1}, {4 * minute, 1}, {7*minute + 30_000 - 1, 1}, {7*minute + 30_000, 2}, {50 * minute, 10}, {52*minute + 30_000, 11},
	} {
		s := start(set)
		for what, got := range map[string]Session{
			"during": s.TakeBreak(t0+c.worked, set),
			"after":  s.Stop(t0+c.worked).TakeBreak(t0+c.worked+minute, set),
		} {
			if got.Run.Length != c.want*time.Minute || got.BreakKind != Short {
				t.Errorf("%s %d ms of work: a %s break of %v, want %d minutes", what, c.worked, got.BreakKind, got.Run.Length, c.want)
			}
		}
	}
}

func TestComplete(t *testing.T) {
	set := settings()
	got := start(set).Complete(t0+5*minute, "b", true)
	same(t, "during work", got, Session{Rev: "r", Task: "b", Mode: Pomodoro, Phase: Over, Number: 1,
		Run:   Run{Started: t0, Counted: 5 * time.Minute},
		Ended: Ended{Kind: Completed, Worked: 5 * time.Minute, At: t0 + 5*minute, RunStarted: t0, Task: "a", Elsewhere: true}})
	onBreak := start(set).TakeBreak(t0+5*minute, set)
	got = onBreak.Complete(t0+6*minute, "", false)
	if want := (Ended{Kind: Completed, At: t0 + 6*minute, RunStarted: t0 + 5*minute, Task: "a"}); got.Ended != want || got.Task != "a" {
		t.Errorf("during a break, with no next task: %+v", got)
	}
}

func TestExtend(t *testing.T) {
	set := settings(autoBreaks)
	end := t0 + 25*minute
	plain := settings()
	over := settled(start(plain), end, plain)
	over.Number = 3
	same(t, "extended", over.Extend(end+2*minute, 5), Session{Rev: "r", Task: "a", Mode: Pomodoro, Phase: Work, Number: 3,
		Run: Run{Started: end + 2*minute, Since: end + 2*minute, Length: 5 * time.Minute}})
	auto := settled(start(set), end+minute, set)
	if got := auto.Extend(end+minute, 15); got.Phase != Work || got.Number != 1 || got.Run.Length != 15*time.Minute {
		t.Errorf("in place of the break: %+v", got)
	}

	byHand := start(plain).Stop(t0 + 10*minute)
	countdown := start(settings(mode(Countdown))).Stop(t0 + 10*minute)
	for what, c := range map[string]struct {
		s    Session
		now  int64
		want bool
	}{
		"just before ten minutes": {over, end + 10*minute - 1, true},
		"at ten minutes":          {over, end + 10*minute, false},
		"stopped by hand":         {byHand, t0 + 11*minute, true},
		"a countdown":             {countdown, t0 + 11*minute, true},
		"flowtime":                {start(settings(mode(Flowtime))).Stop(t0 + minute), t0 + 2*minute, false},
		"a paused auto break":     {auto.Pause(end + 2*minute), end + 3*minute, true},
		"a break by hand":         {over.TakeBreak(end, plain), end + minute, false},
		"a break cutting work":    {start(plain).TakeBreak(t0+minute, plain), t0 + 2*minute, false},
		"after a break":           {auto.EndBreak(end + 2*minute), end + 3*minute, false},
		"after a completion":      {start(plain).Complete(t0+minute, "", false), t0 + 2*minute, false},
		"during work":             {start(plain), t0 + minute, false},
	} {
		if got := c.s.CanExtend(c.now); got != c.want {
			t.Errorf("%s: can extend %v", what, got)
		}
		if got := c.s.Extend(c.now, 5) != c.s; got != c.want {
			t.Errorf("%s: extended %v", what, got)
		}
	}
	same(t, "no minutes", over.Extend(end, 0), over)
}

func TestMove(t *testing.T) {
	flow := start(settings(mode(Flowtime)))
	want := Session{Rev: "r", Task: "b", Mode: Flowtime, Phase: Work, Number: 1, Run: Run{Started: t0, Since: t0 + 9*minute, Counted: 9 * time.Minute}}
	same(t, "running flowtime", flow.Move(t0+9*minute, "b"), want)
	want.Run.Counted, want.Run.Since = 5*time.Minute, 0
	same(t, "paused flowtime", flow.PauseElsewhere(t0+5*minute).Move(t0+9*minute, "b"), want)

	s := start(settings())
	s.Number = 3
	idle := s.Move(t0+minute, "b")
	same(t, "a pomodoro", idle, Session{Rev: "r", Task: "b", Mode: Pomodoro, Phase: Idle, Number: 3, Run: Run{Started: t0 + minute}})
	same(t, "the same task", s.Move(t0+minute, "a"), s)
	if !flow.CarriesOn() || s.CarriesOn() || flow.Stop(t0+minute).CarriesOn() {
		t.Error("only flowtime work carries on")
	}
}

func TestStoppedElsewhere(t *testing.T) {
	s := start(settings())
	s.Entry = "e"
	s = s.PauseElsewhere(t0 + 5*minute)
	if !s.StoppedElsewhere || s.Running() || s.Entry != "" || s.Elapsed(t0+9*minute) != 5*time.Minute {
		t.Errorf("paused: %+v", s)
	}
	for what, next := range map[string]Session{
		"resumed": s.Resume(t0 + 6*minute), "stopped": s.Stop(t0 + 6*minute), "a break": s.TakeBreak(t0+6*minute, settings()),
		"completed": s.Complete(t0+6*minute, "", false), "moved": s.Move(t0+6*minute, "b"),
	} {
		if next.StoppedElsewhere {
			t.Errorf("%s, and still noted", what)
		}
	}
}

func TestReplacedAt(t *testing.T) {
	set := settings()
	now := t0 + 60*minute
	s := start(set).Pause(t0 + 5*minute).Resume(t0 + 10*minute) // this stretch began at 10 minutes
	other := Session{}.Start(t0+20*minute, "b", set, 0)
	for what, c := range map[string]struct {
		by   Session
		want int64
	}{
		"paused":          {s.Pause(t0 + 12*minute), t0 + 12*minute},
		"paused, resumed": {s.Pause(t0 + 12*minute).Resume(t0 + 15*minute), t0 + 12*minute},
		"stopped":         {s.Stop(t0 + 13*minute), t0 + 13*minute},
		"a break":         {s.TakeBreak(t0+14*minute, set), t0 + 14*minute},
		"completed":       {s.Complete(t0+14*minute, "c", false), t0 + 14*minute},
		"left":            {s.Move(t0+16*minute, "b"), t0 + 16*minute},
		"other work":      {other, t0 + 20*minute},
		"older work":      {Session{}.Start(t0-9*minute, "b", set, 0), now},
		"an older pause":  {start(set).Pause(t0 + 2*minute), now},
	} {
		if got := s.ReplacedAt(c.by, now); got != c.want {
			t.Errorf("%s: %d minutes in, want %d", what, (got-t0)/minute, (c.want-t0)/minute)
		}
	}
}
