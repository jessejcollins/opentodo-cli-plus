package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Moves a repeat makes anyway: t doesn't move a repeating task due today to
// tomorrow when it repeats tomorrow, nor T an overdue one to today when it
// repeats today. c completes it and K skips it, which does the same and
// keeps the record straight. A task that repeats every day is never moved
// to tomorrow while it is due today or overdue. s still moves it anywhere.
//
// When a task repeats next, OpenTodo says (its dates ahead): otclip doesn't
// work out the rules itself. It asks for the selected task, and for each
// task t or T moves that it doesn't know about yet.

// nextRepeat is what OpenTodo said of a series' next date.
type nextRepeat struct {
	// next is the date it repeats on after its current one, when that is
	// today or tomorrow; "" when it is later, or when there is no next.
	next string
	// failed is set when asking failed: nothing is refused for it then.
	failed bool
}

// datesAheadMsg brings back what was asked, by repeatKey; then, if set, is
// what was waiting for it.
type datesAheadMsg struct {
	got  map[string]nextRepeat
	then func(m *Model) tea.Cmd
}

// repeatsDaily reports whether rule repeats every day. OpenTodo stores rules
// in one canonical form, lowercase with single spaces.
func repeatsDaily(rule string) bool {
	return rule == "every day" || strings.HasPrefix(rule, "every day ")
}

// needsDatesAhead reports whether what t and T do to t depends on its next
// date: an open series due today or overdue that doesn't repeat every day.
func (m Model) needsDatesAhead(t api.Task) bool {
	return t.IsSeries() && t.Due != nil && t.CompletedAt == nil && t.DeletedAt == nil &&
		t.Due.Date <= m.today().Format(time.DateOnly) && !repeatsDaily(*t.Recurrence)
}

// repeatKey is what the answer about t holds for: its id, date and rule,
// and today. A change to any of them asks again.
func (m Model) repeatKey(t api.Task) string {
	return t.ID + " " + t.Due.Date + " " + *t.Recurrence + " " + m.today().Format(time.DateOnly)
}

// repeatRefusal says why t or T may not move t to day (today or tomorrow),
// or "" when it may.
func (m Model) repeatRefusal(t api.Task, day string) string {
	if !t.IsSeries() || t.Due == nil || t.CompletedAt != nil {
		return ""
	}
	now := m.today()
	today := now.Format(time.DateOnly)
	switch day {
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		if t.Due.Date > today {
			return ""
		}
	case today:
		if t.Due.Date >= today {
			return ""
		}
	default:
		return ""
	}
	why := ""
	if repeatsDaily(*t.Recurrence) {
		why = "repeats every day"
	} else if r := m.datesAhead[m.repeatKey(t)]; r.next == day {
		dayName := agenda.DayTitle(day, now)
		if i := strings.Index(dayName, " · "); i > 0 {
			dayName = dayName[:i]
		}
		why = "repeats " + strings.ToLower(dayName) + " anyway"
	}
	if why == "" {
		return ""
	}
	return quote(t) + " " + why + ": " + keyName(m.keys.Complete) + " completes it, " + keyName(m.keys.Skip) + " skips it"
}

// unknownRepeats is those of ts whose next date otclip must ask for first;
// with asked, also those asked about that haven't been answered yet.
func (m Model) unknownRepeats(ts []api.Task, asked bool) []api.Task {
	var out []api.Task
	for _, t := range ts {
		if !m.needsDatesAhead(t) {
			continue
		}
		k := m.repeatKey(t)
		if _, known := m.datesAhead[k]; !known && (asked || !m.datesAsked[k]) {
			out = append(out, t)
		}
	}
	return out
}

// askDatesAhead asks OpenTodo when each of ts repeats next, today or
// tomorrow, and then runs then, if set, with the answers in.
func (m *Model) askDatesAhead(ts []api.Task, then func(m *Model) tea.Cmd) tea.Cmd {
	if len(ts) == 0 || m.st == nil || m.st.API == nil {
		return nil
	}
	now := m.today()
	from, to := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
	keys := make([]string, len(ts))
	for i, t := range ts {
		keys[i] = m.repeatKey(t)
		m.datesAsked[keys[i]] = true
	}
	c := m.st.API
	return func() tea.Msg {
		got := make(map[string]nextRepeat, len(ts))
		for i, t := range ts {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			dates, err := c.DatesAhead(ctx, t.ID, from, to)
			cancel()
			if err != nil {
				got[keys[i]] = nextRepeat{failed: true}
				continue
			}
			r := nextRepeat{}
			for _, d := range dates {
				if d.State == "projected" && d.Date > t.Due.Date {
					r.next = d.Date
					break
				}
			}
			got[keys[i]] = r
		}
		return datesAheadMsg{got: got, then: then}
	}
}

// askSelectedRepeat asks about the selected task, for the bar.
func (m *Model) askSelectedRepeat() tea.Cmd {
	if m.mode != modeNormal {
		return nil
	}
	t, ok := m.selected()
	if !ok {
		return nil
	}
	return m.askDatesAhead(m.unknownRepeats([]api.Task{t}, false), nil)
}

// gotDatesAhead keeps what OpenTodo said. A failed answer is asked again
// after the next refresh.
func (m *Model) gotDatesAhead(msg datesAheadMsg) tea.Cmd {
	for k, r := range msg.got {
		m.datesAhead[k] = r
		delete(m.datesAsked, k)
	}
	if msg.then != nil {
		return msg.then(m)
	}
	return nil
}

// forgetFailedRepeats lets a refresh ask again what failed, and drops what
// no task is any more.
func (m *Model) forgetFailedRepeats() {
	keep := map[string]bool{}
	if m.snap != nil {
		for _, t := range m.snap.Tasks {
			if m.needsDatesAhead(t) {
				keep[m.repeatKey(t)] = true
			}
		}
	}
	for k, r := range m.datesAhead {
		if r.failed || !keep[k] {
			delete(m.datesAhead, k)
		}
	}
}

// moveByKey is t and T: ts move to day, but for those a repeat brings there
// anyway (see repeatRefusal). What otclip doesn't know yet is asked first.
func (m *Model) moveByKey(ts []api.Task, day string) tea.Cmd {
	if ask := m.unknownRepeats(ts, true); len(ask) > 0 {
		return m.askDatesAhead(ask, func(m *Model) tea.Cmd { return m.moveByKey(ts, day) })
	}
	return m.moveAllUnless(ts, agenda.When{Date: day}, func(t api.Task) string { return m.repeatRefusal(t, day) })
}
