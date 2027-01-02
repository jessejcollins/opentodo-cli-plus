package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Moves a repeat makes anyway: t doesn't move a repeating task due today to
// tomorrow when it repeats tomorrow, nor T an overdue one to today when it
// repeats today. c completes it and K skips it, which does the same and
// keeps the record straight. An overdue task can always go to tomorrow, and
// s still moves any of them anywhere.
//
// When a task repeats next, OpenTodo says (its dates ahead): otclip doesn't
// work out the rules itself. That is also where an overdue task catches up:
// its next date, or when that is already past, the first one after today, so
// a daily task one day late repeats today, and one two days late tomorrow.
//
// Nobody should wait for that answer, so otclip asks ahead: for the selected
// task, and after each load for every other one the keys need it for. A key
// pressed before the answer is in shows its change at once all the same, and
// only saving it waits (see actThenAsk).

// nextRepeat is what OpenTodo said of a series' next date.
type nextRepeat struct {
	// next is the date it repeats on after its current one, when that is
	// today, tomorrow or the day after; "" when it is later, or when there is
	// no next.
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

// needsDatesAhead reports whether what t and T do to t depends on its next
// date: an open series due today or overdue.
func (m Model) needsDatesAhead(t api.Task) bool {
	return t.IsSeries() && t.Due != nil && t.CompletedAt == nil && t.DeletedAt == nil &&
		t.Due.Date <= m.today().Format(time.DateOnly)
}

// repeatKey is what the answer about t holds for: its id, date and rule,
// and today, here and in UTC, which an older server goes by (see tooFar). A
// change to any of them asks again.
func (m Model) repeatKey(t api.Task) string {
	now := m.today()
	return t.ID + " " + t.Due.Date + " " + *t.Recurrence + " " + now.Format(time.DateOnly) + " " + now.UTC().Format(time.DateOnly)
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
		if t.Due.Date != today {
			return ""
		}
	case today:
		if t.Due.Date >= today {
			return ""
		}
	default:
		return ""
	}
	if m.datesAhead[m.repeatKey(t)].next != day {
		return ""
	}
	return quote(t) + " repeats " + dayWord(day, now) + " anyway: " + keyName(m.keys.Complete) + " completes it, " +
		keyName(m.keys.Skip) + " skips it"
}

// dayWord names day for a sentence: today, tomorrow, or its weekday, such as
// Thursday.
func dayWord(day string, now time.Time) string {
	name := agenda.DayTitle(day, now)
	if i := strings.Index(name, " · "); i > 0 {
		return strings.ToLower(name[:i])
	}
	if d, err := time.Parse(time.DateOnly, day); err == nil && agenda.DaysBetween(now, d) > 1 && agenda.DaysBetween(now, d) < 7 {
		return d.Weekday().String()
	}
	return name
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

// askDatesAhead asks OpenTodo when each of ts repeats next, from today to
// the day after tomorrow, and then runs then, if set, with the answers in.
func (m *Model) askDatesAhead(ts []api.Task, then func(m *Model) tea.Cmd) tea.Cmd {
	if len(ts) == 0 || m.st == nil || m.st.API == nil {
		return nil
	}
	now := m.today()
	from, to := now.Format(time.DateOnly), now.AddDate(0, 0, 2).Format(time.DateOnly)
	keys := make([]string, len(ts))
	for i, t := range ts {
		keys[i] = m.repeatKey(t)
		m.datesAsked[keys[i]] = true
	}
	c := m.st.API
	return func() tea.Msg {
		answers := make([]nextRepeat, len(ts))
		var wg sync.WaitGroup
		turn := make(chan struct{}, aheadAtOnce)
		for i, t := range ts {
			turn <- struct{}{}
			wg.Go(func() {
				answers[i] = askNextRepeat(c, t, from, to)
				<-turn
			})
		}
		wg.Wait()
		got := make(map[string]nextRepeat, len(ts))
		for i, k := range keys {
			got[k] = answers[i]
		}
		return datesAheadMsg{got: got, then: then}
	}
}

// askNextRepeat asks OpenTodo for t's next date from from to to.
func askNextRepeat(c *api.Client, t api.Task, from, to string) nextRepeat {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dates, err := c.DatesAhead(ctx, t.ID, from, to)
	if err != nil {
		return nextRepeat{failed: true}
	}
	for _, d := range dates {
		if d.State == "projected" && d.Date > t.Due.Date {
			return nextRepeat{next: d.Date}
		}
	}
	return nextRepeat{}
}

// aheadAtOnce is how many series otclip asks about at the same time.
const aheadAtOnce = 4

// askAhead asks about the series nobody pressed a key on yet, those on the
// list shown first. Each answer asks for the next one, until all are known.
// When several fail, the rest waits for the next refresh.
func (m *Model) askAhead() tea.Cmd {
	failed := 0
	for _, r := range m.datesAhead {
		if r.failed {
			failed++
		}
	}
	if m.snap == nil || failed >= aheadAtOnce {
		return nil
	}
	var cmds []tea.Cmd
	ask := func(t api.Task) {
		if len(m.datesAsked) < aheadAtOnce {
			cmds = append(cmds, m.askDatesAhead(m.unknownRepeats([]api.Task{t}, false), nil))
		}
	}
	for _, l := range m.lines {
		if l.kind == lineTask {
			ask(l.task)
		}
	}
	for _, t := range m.snap.Tasks {
		ask(t)
	}
	return tea.Batch(cmds...)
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
	var cmd tea.Cmd
	if msg.then != nil {
		cmd = msg.then(m)
	}
	return tea.Batch(cmd, m.askAhead())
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

// actThenAsk makes the change act to t, whose next date isn't known yet. Its
// row shows the change and the selection moves on right away, while OpenTodo
// is asked. Once the answer is in the change is saved, unless hold finds a
// reason in it not to: then the row is as it was, nothing is saved, and hold's
// command runs instead.
func (m *Model) actThenAsk(t api.Task, act func(m *Model) tea.Cmd, hold func(m *Model) (cmd tea.Cmd, held bool)) tea.Cmd {
	before := m.actions
	save := act(m)
	if m.actions == before {
		return save // it only had something to say
	}
	action := m.actions
	return m.askDatesAhead([]api.Task{t}, func(m *Model) tea.Cmd {
		if cmd, held := hold(m); held {
			m.drop(action)
			return cmd
		}
		return save
	})
}

// moveByKey is t and T: ts move to day, but for those a repeat brings there
// anyway (see repeatRefusal). Several tasks at once are one change, so what
// otclip doesn't know yet of them is asked first.
func (m *Model) moveByKey(ts []api.Task, day string) tea.Cmd {
	move := func(m *Model) tea.Cmd {
		return m.moveAllUnless(ts, agenda.When{Date: day}, func(t api.Task) string { return m.repeatRefusal(t, day) })
	}
	switch ask := m.unknownRepeats(ts, true); {
	case len(ask) == 0:
		return move(m)
	case len(ts) > 1:
		return m.askDatesAhead(ask, move)
	}
	return m.actThenAsk(ts[0], move, func(m *Model) (tea.Cmd, bool) {
		why := m.repeatRefusal(ts[0], day)
		if why == "" {
			return nil, false
		}
		return m.flash(why, true), true
	})
}

// A day too far, for now. OpenTodo counts "today" for a completion or a skip
// by its server's own date (UTC, unless the server sets TZ), not yours:
// OpenTodoApp/OpenTodo#3501. In your evening, that date is already tomorrow,
// so an overdue task that catches up lands a day later than it should.
// otclip can tell for a task that repeats every day: it should land the day
// after its due date, or, when that has passed, tomorrow. Where OpenTodo's
// own dates ahead say it lands later, c and K ask first. Once OpenTodo
// counts in your time zone, its dates ahead agree and nothing asks; this can
// come out then.

// repeatsDaily reports whether a rule repeats every day.
func repeatsDaily(rule string) bool {
	return rule == "every day" || strings.HasPrefix(rule, "every day ")
}

// catchesUpDaily reports whether t is an overdue task that repeats every day.
func (m Model) catchesUpDaily(t api.Task) bool {
	return m.needsDatesAhead(t) && repeatsDaily(*t.Recurrence) && t.Due.Date < m.today().Format(time.DateOnly)
}

// tooFar says where completing or skipping t puts it, by what OpenTodo
// said, and where it should, when that is earlier. ok is false otherwise,
// and when otclip doesn't know.
func (m Model) tooFar(t api.Task) (lands, should string, ok bool) {
	if !m.catchesUpDaily(t) {
		return "", "", false
	}
	due, err := time.Parse(time.DateOnly, t.Due.Date)
	if err != nil {
		return "", "", false
	}
	now := m.today()
	should = due.AddDate(0, 0, 1).Format(time.DateOnly)
	if should < now.Format(time.DateOnly) {
		should = now.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	lands = m.datesAhead[m.repeatKey(t)].next
	return lands, should, lands > should
}

// completeByKey is c on open tasks, and skipByKey K. When one of ts would
// land a day too far (see tooFar), otclip asks first.
func (m *Model) completeByKey(ts []api.Task) tea.Cmd { return m.confirmTooFar(ts, true) }
func (m *Model) skipByKey(ts []api.Task) tea.Cmd     { return m.confirmTooFar(ts, false) }

func (m *Model) confirmTooFar(ts []api.Task, completing bool) tea.Cmd {
	act := func(m *Model) tea.Cmd { return m.completeOrSkip(ts, completing) }
	if m.mode != modeNormal { // the Focus screen doesn't ask
		return act(m)
	}
	hold := func(m *Model) (tea.Cmd, bool) { return m.askTooFar(ts, completing) }
	daily := slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return !m.catchesUpDaily(t) })
	ask := m.unknownRepeats(daily, true)
	if len(ask) > 0 && len(ts) == 1 {
		return m.actThenAsk(ts[0], act, hold)
	}
	then := func(m *Model) tea.Cmd {
		if cmd, held := hold(m); held {
			return cmd
		}
		return act(m)
	}
	if len(ask) > 0 {
		return m.askDatesAhead(ask, then)
	}
	return then(m)
}

// askTooFar asks whether to complete or skip ts anyway when one of them would
// land a day too far, and reports whether one would. When something else has
// come on the screen meanwhile, it says instead that they were left alone.
func (m *Model) askTooFar(ts []api.Task, completing bool) (tea.Cmd, bool) {
	i := slices.IndexFunc(ts, func(t api.Task) bool { _, _, far := m.tooFar(t); return far })
	if i < 0 {
		return nil, false
	}
	if m.mode != modeNormal {
		what := "Not skipped: "
		if completing {
			what = "Not completed: "
		}
		return m.flash(what+quote(ts[i])+" would land a day too far", true), true
	}
	m.setTargets(ts)
	m.farCompleting = completing
	m.mode = modeConfirmTooFar
	return nil, true
}

// completeOrSkip completes or skips ts, without asking.
func (m *Model) completeOrSkip(ts []api.Task, completing bool) tea.Cmd {
	if completing {
		return m.forEach(m.subtasksFirst(ts), "Completed %s", "complete", m.complete)
	}
	return m.forEach(ts, "Skipped %s", "skip", m.skip)
}

// tooFarPrompt asks whether to complete or skip the targets anyway; tooFarWhy,
// below it, says why.
func (m Model) tooFarPrompt() string {
	now, far := m.today(), 0
	var lands, should string
	for _, t := range m.targets {
		if l, s, ok := m.tooFar(t); ok {
			far, lands, should = far+1, l, s
		}
	}
	doing, verb := "Skipping", "Skip"
	if m.farCompleting {
		doing, verb = "Completing", "Complete"
	}
	if len(m.targets) == 1 {
		return doing + " " + quote(m.target) + " moves it to " + dayWord(lands, now) + ", not " + dayWord(should, now) + ". " + verb + " anyway?"
	}
	return doing + " moves " + strconv.Itoa(far) + " of these a day too far. " + verb + " anyway?"
}

const tooFarWhy = "OpenTodo goes by its server's date, which is already tomorrow."

// tooFarCanceled says what puts the targets where they belong instead: t
// or T in place of a skip, or after a completion.
func (m Model) tooFarCanceled() string {
	what := "Skip"
	if m.farCompleting {
		what = "Complete"
	}
	if len(m.targets) == 1 {
		if _, should, ok := m.tooFar(m.target); ok {
			k := m.keys.Tomorrow
			if should == m.today().Format(time.DateOnly) {
				k = m.keys.Today
			}
			hint := keyName(k) + " moves it to " + dayWord(should, m.today())
			if m.farCompleting {
				hint = "after completing, " + hint
			}
			return what + " canceled: " + hint
		}
	}
	return what + " canceled"
}
