package session

import (
	"context"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// recentEntries is how many time entries Today looks through.
const recentEntries = 200

// Worked is the time that the user worked with the focus timer today.
type Worked struct {
	Done         time.Duration // in the stretches that are over
	RunningSince int64         // when the one that runs began, 0 for none
}

// Total is the time worked today until now.
func (w Worked) Total(now int64) time.Duration {
	if w.RunningSince == 0 {
		return w.Done
	}
	return w.Done + span(w.RunningSince, now)
}

// Today adds up the focus time logged since midnight.
func (s *Session) Today(ctx context.Context) (Worked, error) {
	s.busy.Lock()
	defer s.busy.Unlock()
	entries, err := s.api.TimeEntries(ctx, recentEntries)
	if err != nil {
		return Worked{}, explain(err)
	}
	y, m, d := time.UnixMilli(s.Now()).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.Local).UnixMilli()
	var w Worked
	for _, e := range entries {
		switch {
		case e.Focus == nil || e.UserID != s.user || e.StartedAt < midnight:
		case e.EndedAt == nil:
			w.RunningSince = e.StartedAt
		default:
			w.Done += span(e.StartedAt, *e.EndedAt)
		}
	}
	return w, nil
}

func span(from, to int64) time.Duration {
	return time.Duration(max(0, to-from)) * time.Millisecond
}

// ModeName is what the screen calls a timer.
func ModeName(mode timer.Mode) string {
	switch mode {
	case timer.Pomodoro:
		return "Pomodoro"
	case timer.Flowtime:
		return "Flowtime"
	case timer.Countdown:
		return "Countdown"
	}
	return string(mode)
}
