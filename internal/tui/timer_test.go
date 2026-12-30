package tui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// pass lets time go by, on the server and here, and draws the screen again.
func (h *harness) pass(d time.Duration) {
	h.srv.ClockAhead += d
	h.send(spinner.TickMsg{})
	h.send(spinner.TickMsg{}) // to see what the first one did
}

// phone is another device of the user's.
func (h *harness) phone() *session.Session {
	h.t.Helper()
	c, err := api.New(h.srv.URL, fakeserver.Token, "test")
	if err != nil {
		h.t.Fatal(err)
	}
	path := filepath.Join(h.t.TempDir(), "phone.json")
	dev, err := pushsync.Open(c, path, h.srv.URL)
	if err != nil {
		h.t.Fatal(err)
	}
	dev.SetClock(func() int64 { return time.Now().Add(h.srv.ClockAhead).UnixMilli() })
	me, err := c.Me(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	s, err := session.Open(c, dev, path, h.srv.URL, me.User.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

// shows checks that the screen says each of wants.
func (h *harness) shows(wants ...string) {
	h.t.Helper()
	screen := h.screen()
	for _, w := range wants {
		if !strings.Contains(screen, w) {
			h.t.Errorf("the screen doesn't say %q:\n%s", w, screen)
		}
	}
}

func (h *harness) hides(wants ...string) {
	h.t.Helper()
	screen := h.screen()
	for _, w := range wants {
		if strings.Contains(screen, w) {
			h.t.Errorf("the screen says %q:\n%s", w, screen)
		}
	}
}

// id is the id of the task titled title.
func (h *harness) id(title string) string {
	h.t.Helper()
	id, t := h.srv.TaskByTitle(title)
	if t == nil {
		h.t.Fatalf("no task %q", title)
	}
	return id
}

// setTimer changes a setting of the timer on the phone, and reads it here.
func (h *harness) setTimer(fields map[string]any) {
	h.t.Helper()
	if err := h.phone().SetPrefs(h.t.Context(), fields); err != nil {
		h.t.Fatal(err)
	}
	h.send(timerPollMsg{})
}

func TestFocusTimerFromStartToEnd(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Pay rent")
	h.key("?")
	h.shows("focus timer", "Focus timer")
	h.key("?", "F")
	h.shows("Pay rent", "Pomodoro · Work · 1 of 4 · until", "pause", "complete", "take a break", "back, and it goes on")
	h.hides("Water the plants")
	if e := h.srv.Entries(); len(e) != 1 || e[0]["taskId"] != h.id("Pay rent") || e[0]["endedAt"] != nil {
		t.Fatalf("the time entries are %v", e)
	}
	// Back in the list, the time stays in sight.
	h.key("esc")
	h.pass(5 * time.Minute)
	h.shows("Water the plants")
	if n := len(regexp.MustCompile(`▸ (20:00|19:5\d)`).FindAllString(h.screen(), -1)); n != 2 {
		t.Errorf("the header and the task's row should show the time left, %d do:\n%s", n, h.screen())
	}
	if title := h.m.View().WindowTitle; !regexp.MustCompile(`^(20:00|19:5\d) · otclip$`).MatchString(title) {
		t.Errorf("the window's title is %q", title)
	}

	h.key("gF")
	h.shows("5m worked in focus today")
	h.key("space")
	h.shows("Work · 1 of 4 · paused", "resume")
	h.key("esc")
	h.shows("‖ ", "paused")
	h.key("gF", "space")
	h.pass(21 * time.Minute)
	h.shows("Session done", "25m worked in focus today", "take the break", "5 more minutes")
	h.key("esc")
	h.shows("session done")
	h.key("gF", "space")
	h.shows("Pomodoro · Break · until", "end the break")
	h.hides("stop")
	h.key("esc")
	h.pass(6 * time.Minute)
	h.shows("The break is over · g", "break over")
	h.key("gF")
	h.shows("The break is over · 2 of 4", "start the next session")
	h.key("space")
	h.shows("Work · 2 of 4")
	h.key("s")
	h.shows("Session done")
}

func TestCompletingInFocusGoesOn(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Pay rent")
	h.key("f")
	h.selectTask("Water the plants")
	h.key("f")
	h.key("gF")
	first, _ := h.model().timerTask()
	h.shows("Pomodoro · 1 of 4", "next in focus", first.Title)
	h.key("n")
	second, _ := h.model().timerTask()
	if second.ID == first.ID || second.ID == "" {
		t.Fatalf("n went from %q to %q", first.Title, second.Title)
	}
	h.key("n", "space")
	h.pass(3 * time.Minute)
	h.key("enter")
	h.shows("✓ Completed “"+first.Title+"”", second.Title, "start the next session")
	if h.serverTask(first.Title)["completed_at"] == nil && first.Recurrence == nil {
		t.Error("the task isn't completed")
	}
	if e := h.srv.Entries()[0]; e["endedAt"] == nil {
		t.Error("its time still runs")
	}
	h.key("space")
	if st := h.model().timerSession(); !st.Running() || st.Task != second.ID {
		t.Errorf("the session is %+v", st)
	}
	// Completed in the list, too.
	h.key("esc")
	h.selectTask(second.Title)
	h.key("c")
	if st := h.model().timerSession(); st.Underway() || st.Ended.Kind != timer.Completed {
		t.Errorf("the session of a completed task is %+v", st)
	}
	h.hides("▸ ")
}

func TestStartingOnAnotherTaskCanBeUndone(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Pay rent")
	h.key("F", "esc")
	h.pass(10 * time.Minute)
	h.selectTask("Water the plants")
	h.key("F")
	h.shows("Water the plants", "Left “Pay rent”: ctrl+z goes back to it")
	h.key("ctrl+z")
	h.shows("Pay rent")
	if st := h.model().timerSession(); st.Task != h.id("Pay rent") || !st.Running() || st.Elapsed(h.model().opt.Session.Now()) < 10*time.Minute {
		t.Errorf("the session is %+v", st)
	}
	// On its own task, F only shows it.
	h.key("esc")
	h.selectTask("Pay rent")
	n := len(h.srv.Entries())
	h.key("F")
	h.shows("Pomodoro · Work")
	if len(h.srv.Entries()) != n {
		t.Error("F on the task in focus started again")
	}
}

func TestFocusTimerFollowsOtherDevices(t *testing.T) {
	h := newHarness(t, false)
	h.key("gF", "esc") // from now on otclip follows the session
	phone := h.phone()
	if _, _, err := phone.Start(t.Context(), "", h.id("Pay rent"), 0); err != nil {
		t.Fatal(err)
	}
	h.model().opt.Session.Sync(t.Context())
	h.pass(time.Second)
	h.shows("▸ ")

	// What was changed there meanwhile is shown, not changed again.
	if _, err := phone.Toggle(t.Context(), phone.State().Rev); err != nil {
		t.Fatal(err)
	}
	h.key("gF")
	h.shows("paused")
	h.key("space")
	h.shows("Work · 1 of 4 · until")
	phone.Sync(t.Context())
	if _, err := phone.Break(t.Context(), phone.State().Rev); err != nil {
		t.Fatal(err)
	}
	h.key("space")
	h.shows("changed on another device", "Pomodoro · Break · until")

	// A task completed there ends it.
	h.key("b", "space")
	h.srv.SetTaskField(h.id("Pay rent"), "completed_at", now.UnixMilli())
	h.key("ctrl+r")
	h.shows("“Pay rent” is done or deleted", "so its session is over")
	if h.srv.Entries()[0]["endedAt"] == nil {
		t.Error("its time still runs")
	}
}

func TestCountdownAsksForItsLength(t *testing.T) {
	h := newHarness(t, false)
	h.setTimer(map[string]any{timer.FieldMode: timer.Countdown})
	h.key("gF", "esc")
	h.selectTask("Pay rent")
	h.key("F")
	h.shows("How long, on “Pay rent”?", "→ 25m", "such as 10, 20, 40 or 1h30")
	h.key("4")
	h.shows("a length from 5 to 180 minutes")
	h.key("enter")
	if h.model().timerSession().Underway() {
		t.Fatal("4 minutes is too short")
	}
	h.key("0", "enter")
	h.shows("Countdown · Work · until")
	if left, _ := h.model().timerSession().Left(h.model().opt.Session.Now()); left < 39*time.Minute || left > 40*time.Minute {
		t.Errorf("%s left", timer.Clock(left))
	}
	h.pass(41 * time.Minute)
	h.shows("Session done", "start another session")
	h.key("+")
	h.shows("Countdown · Work · until")
	if left, _ := h.model().timerSession().Left(h.model().opt.Session.Now()); left < 4*time.Minute || left > 5*time.Minute {
		t.Errorf("%s left after five more minutes", timer.Clock(left))
	}
	h.key("s", "space")
	h.shows("→ 40m")
	h.key("esc")
	h.shows("Session done")
}

func TestFlowtimeCountsUp(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Pay rent")
	h.key("f")
	h.selectTask("Water the plants")
	h.key("f", "gF")
	h.shows("Pomodoro · 1 of 4")
	h.key("m")
	h.shows("Flowtime")
	if h.srv.Pref(timer.FieldMode) != string(timer.Flowtime) {
		t.Error("the timer isn't kept in OpenTodo")
	}
	h.key("space")
	h.pass(50 * time.Minute)
	h.shows("Flowtime · Work", "50m worked in focus today")
	h.key("n")
	h.shows("Flowtime · Work")
	if n := len(h.srv.Entries()); n != 2 {
		t.Errorf("%d time entries for two tasks", n)
	}
	h.key("m")
	h.shows("The timer can change once this session is over")
	h.key("b")
	if left, _ := h.model().timerSession().Left(h.model().opt.Session.Now()); left < 9*time.Minute || left > 10*time.Minute {
		t.Errorf("the break is %s", timer.Clock(left))
	}
}

func TestFocusTimerSettings(t *testing.T) {
	h := newHarness(t, false)
	h.key(",")
	for _, row := range settingRows() {
		if row.name == "Focus timer" {
			break
		}
		h.key("down")
	}
	h.key("enter")
	h.shows("Focus timer", "Pomodoro", "25 minutes", "4 sessions", "10, 20, 40", "kept in OpenTodo")
	h.key("down", "enter", "999")
	h.shows("a number from 1 to 180")
	h.key("enter", "backspace", "backspace", "backspace", "50", "enter")
	h.shows("50 minutes")
	h.key("down", "down", "down", "down", "enter", "down", "enter") // both automatic starts
	h.key("down", "down", "enter", "15 45", "enter")
	h.key("down", "enter", "enter")
	h.shows("15, 45", "long")
	for f, want := range map[string]any{timer.FieldWork: 50.0, timer.FieldAutoStart: "both", timer.FieldPresets: "15,45", timer.FieldSound: "on", timer.FieldAlert: "long"} {
		if got := h.srv.Pref(f); got != want {
			t.Errorf("%s is %v, want %v", f, got, want)
		}
	}
	h.key("esc")
	h.shows("Settings", "Accessibility", "50 minutes, then 5 or 15 of break")
	h.key("esc")
	h.selectTask("Pay rent")
	h.key("F", ",", "enter", "esc") // from the Focus screen, and back to it
	h.shows("Pomodoro · Work")
}

func TestAutomaticStartsAreAnnounced(t *testing.T) {
	h := newHarness(t, false)
	h.setTimer(map[string]any{timer.FieldAutoStart: "both"})
	h.selectTask("Pay rent")
	h.key("F", "esc")
	h.pass(25*time.Minute + time.Second)
	h.shows("Focus session done: time for a break", "▸ break ")
	h.pass(5 * time.Minute)
	h.shows("The break is over: the next session started")
	h.key("gF")
	h.shows("Pomodoro · Work · 2 of 4 · until")
}

func TestTheBellRingsWhereTheSessionIs(t *testing.T) {
	h := newHarness(t, false)
	h.setTimer(map[string]any{timer.FieldSound: "on", timer.FieldAlert: "long"})
	h.selectTask("Pay rent")
	h.key("F")
	bells := func() int {
		h.srv.ClockAhead += 26 * time.Minute
		n := 0
		var run func(cmd tea.Cmd)
		run = func(cmd tea.Cmd) {
			if cmd == nil {
				return
			}
			done := make(chan tea.Msg, 1)
			go func() { done <- cmd() }()
			select {
			case msg := <-done:
				switch msg := msg.(type) {
				case tea.BatchMsg:
					for _, c := range msg {
						run(c)
					}
				case tea.RawMsg:
					n++
				case nil, spinner.TickMsg:
				default:
					var next tea.Cmd
					h.m, next = h.m.Update(msg)
					run(next)
				}
			case <-time.After(300 * time.Millisecond): // a timer
			}
		}
		var cmd tea.Cmd
		h.m, cmd = h.m.Update(spinner.TickMsg{})
		run(cmd)
		return n
	}
	if n := bells(); n != 1 || h.model().timer.rings != longRings-1 {
		t.Errorf("it rang %d times, with %d to go", n, h.model().timer.rings)
	}
	h.key("space") // which also stops it
	if h.model().timer.rings != 0 {
		t.Error("a key should stop the bell")
	}
	phone := h.phone()
	phone.Sync(t.Context())
	if _, _, err := phone.Start(t.Context(), phone.State().Rev, h.id("Water the plants"), 0); err != nil {
		t.Fatal(err)
	}
	h.send(timerPollMsg{})
	if n := bells(); n != 0 {
		t.Errorf("it rang %d times for a session on the phone", n)
	}
}

func TestFirstReadLeavesTheKeysWorking(t *testing.T) {
	h := newHarness(t, false)
	h.srv.PageOps = 2
	for i := range 10 {
		h.srv.WriteAs("phone", "time_entry", "old", "task_id", "x", int64(i+1))
	}
	gate := make(chan bool)
	pages := 0
	h.srv.BeforePull = func() {
		if pages++; pages > 2 {
			<-gate
		}
	}
	answers := func(what string, fn func()) {
		t.Helper()
		done := make(chan bool)
		go func() { fn(); done <- true }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("otclip hangs: %s", what)
		}
	}
	h.selectTask("Pay rent")
	answers("on F", func() { h.key("F") })
	answers("drawing it", func() {
		h.shows("Getting the focus timer ready", "Your session on “Pay rent” starts right after", "40%", "back to your list")
	})
	answers("back in the list", func() {
		h.key("space", "enter", "esc", "j")
		h.shows("focus timer 40%", "Water the plants")
	})
	answers("in the settings", func() {
		h.key(",", "down", "down", "down", "enter")
		h.shows("Reading your settings from OpenTodo, just this once… 40%")
		h.key("esc", "esc")
	})
	if h.serverTask("Pay rent")["completed_at"] != nil {
		t.Error("a key did something to the task")
	}
	close(gate)
	h.send(timerReadMsg{h.model().opt.Session.Sync(t.Context())})
	h.shows("The focus timer is ready: F on a task starts a session")
	if len(h.srv.Entries()) != 1 { // the phone's
		t.Error("a session started that the user had left")
	}
	h.key("F")
	h.shows("Pomodoro · Work")
}

func TestFirstReadStartsTheSession(t *testing.T) {
	h := newHarness(t, false)
	h.srv.FailWrites(1)
	h.selectTask("Pay rent")
	h.key("F")
	h.shows("the server is down", "try again")
	h.key("space")
	h.shows("Pay rent", "Pomodoro · Work")
}

func TestFocusTimerNeedsFullAccess(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{Scope: "read"}, Options{})
	h.selectTask("Pay rent")
	h.key("F")
	h.shows("needs an API token with Full access")
	h.key("esc")
	h.shows("Water the plants")

	h = newHarnessWith(t, false, fakeserver.Options{Old: true}, Options{})
	h.selectTask("Pay rent")
	h.key("F")
	h.shows("the focus timer needs OpenTodo " + session.MinVersion)
}

func TestFocusTimerIsForOneOpenTask(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Pay rent")
	h.key("x", "down", "x", "F")
	h.shows("works on one task at a time")
	if h.model().timer.open {
		t.Error("the Focus screen opened")
	}
	h.key("esc", "Q")
	h.hides("Your focus session goes on")
	h.key("n", "F", "Q")
	h.shows("Your focus session goes on in OpenTodo.")
	h.key("n")
	h.shows("Pomodoro · Work")
	h.key("gt")
	h.shows("Water the plants")
}
