package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

var now = time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local) // a Wednesday

type harness struct {
	t   *testing.T
	srv *fakeserver.Server
	m   tea.Model
}

func newHarness(t *testing.T, encrypted bool) *harness {
	t.Helper()
	return newHarnessWith(t, encrypted, fakeserver.Options{}, Options{})
}

// newHarnessWith is newHarness with the fake server's and the interface's
// own options set.
func newHarnessWith(t *testing.T, encrypted bool, opt fakeserver.Options, ui Options) *harness {
	t.Helper()
	opt.Today = now
	if encrypted {
		opt.Passphrase, opt.Iterations = "pw", 1000
	}
	srv, err := fakeserver.New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	c, _ := api.New(srv.URL, fakeserver.Token, "test")
	me, err := c.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(c, me, srv.Key())
	if err != nil {
		t.Fatal(err)
	}
	device := filepath.Join(t.TempDir(), "device.json")
	if st.Device, err = pushsync.Open(c, device, srv.URL); err != nil {
		t.Fatal(err)
	}
	st.Device.SetClock(func() int64 { return time.Now().Add(srv.ClockAhead).UnixMilli() }) // see harness.pass
	if ui.Session, err = session.Open(c, st.Device, device, srv.URL, me.User.ID); err != nil {
		t.Fatal(err)
	}
	ui.Store, ui.Now, ui.UpcomingDays = st, func() time.Time { return now }, 14
	m := New(ui)
	h := &harness{t: t, srv: srv, m: m}
	h.send(tea.WindowSizeMsg{Width: 100, Height: 40})
	h.drain(m.Init())
	return h
}

// drain runs commands and feeds their messages back, the way the Bubble Tea
// runtime would. Timers (status, refresh, debounce) and spinner frames are
// dropped so the test does not wait on them. A load, a change and whatever
// else the server is answering are waited for, however slow the computer is.
func (h *harness) drain(cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	var late []chan tea.Msg // not back yet: timers, and what is slow
	handle := func(msg tea.Msg) {
		switch msg := msg.(type) {
		case nil, spinner.TickMsg:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			var next tea.Cmd
			h.m, next = h.m.Update(msg)
			queue = append(queue, next)
		}
	}
	giveUp := time.Now().Add(10 * time.Second)
	for {
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			if c == nil {
				continue
			}
			ch := make(chan tea.Msg, 1)
			go func() { ch <- c() }()
			select {
			case msg := <-ch:
				handle(msg)
			case <-time.After(120 * time.Millisecond):
				late = append(late, ch)
			}
		}
		late = slices.DeleteFunc(late, func(ch chan tea.Msg) bool {
			select {
			case msg := <-ch:
				handle(msg)
				return true
			default:
				return false
			}
		})
		if len(queue) > 0 {
			continue
		}
		m := h.model()
		waiting := m.loading || m.inflight > 0
		if h.srv.BeforePull == nil { // else the test holds the timer's answers back
			waiting = waiting || m.timer.busy || m.timer.ending || m.timer.reading || h.srv.Busy()
		}
		if len(late) == 0 || !waiting || time.Now().After(giveUp) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (h *harness) send(msg tea.Msg) {
	var cmd tea.Cmd
	h.m, cmd = h.m.Update(msg)
	h.drain(cmd)
}

func (h *harness) key(keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			h.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		case "f2":
			h.send(tea.KeyPressMsg{Code: tea.KeyF2})
		case "tab":
			h.send(tea.KeyPressMsg{Code: tea.KeyTab})
		case "shift+tab":
			h.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		case "right":
			h.send(tea.KeyPressMsg{Code: tea.KeyRight})
		case "left":
			h.send(tea.KeyPressMsg{Code: tea.KeyLeft})
		case "delete":
			h.send(tea.KeyPressMsg{Code: tea.KeyDelete})
		case "backspace":
			h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		case "ctrl+k":
			h.send(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
		case "ctrl+z":
			h.send(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
		case "ctrl+y":
			h.send(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
		case "ctrl+r":
			h.send(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
		case "ctrl+a":
			h.send(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
		case "shift+up":
			h.send(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift})
		case "shift+down":
			h.send(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})
		case "ctrl+n":
			h.send(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
		case "up":
			h.send(tea.KeyPressMsg{Code: tea.KeyUp})
		case "down":
			h.send(tea.KeyPressMsg{Code: tea.KeyDown})
		case "space":
			h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		default:
			for _, r := range k {
				h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
	}
}

func (h *harness) screen() string {
	return ansi.Strip(h.m.View().Content)
}

func (h *harness) model() Model { return h.m.(Model) }

// listed reports whether a task titled title is in the current view.
func (h *harness) listed(title string) bool {
	for _, l := range h.model().lines {
		if l.kind == lineTask && l.task.Title == title {
			return true
		}
	}
	return false
}

// groupOf returns the group the task titled title is listed in, or "".
func (h *harness) groupOf(title string) string {
	for _, l := range h.model().lines {
		if l.kind == lineTask && l.task.Title == title {
			return l.group
		}
	}
	return ""
}

// selectTask moves the cursor onto the task titled title.
func (h *harness) selectTask(title string) {
	h.t.Helper()
	m := h.model()
	for i, l := range m.lines {
		if l.kind == lineTask && l.task.Title == title {
			m.cursor, m.selID = i, l.task.ID
			h.m = m
			return
		}
	}
	h.t.Fatalf("task %q not listed:\n%s", title, h.screen())
}

func (h *harness) selectedTitle() string {
	t, _ := h.model().selected()
	return t.Title
}

func (h *harness) serverTask(title string) map[string]any {
	h.t.Helper()
	_, t := h.srv.TaskByTitle(title)
	if t == nil {
		h.t.Fatalf("no task %q on the server", title)
	}
	return t
}

func dueDate(t map[string]any) string {
	if d, ok := t["due"].(map[string]any); ok {
		return d["date"].(string)
	}
	return ""
}

func TestTodayView(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		s := h.screen()
		for _, want := range []string{"Overdue", "Pay rent", "Today · Wed Dec 2", "Standup notes", "09:30",
			"This Evening", "Read chapter 3", "#Work", "@errands", "Upcoming"} {
			if !strings.Contains(s, want) {
				t.Errorf("encrypted=%v: screen lacks %q:\n%s", encrypted, want, s)
			}
		}
		if c := h.model().counts; c[viewToday] != 6 || c[viewUpcoming] != 5 {
			t.Errorf("encrypted=%v: counts = %v, want 6 today and 5 upcoming", encrypted, c)
		}
		for _, absent := range []string{"Already done", "Someday idea", "Dentist", "enc:"} {
			if strings.Contains(s, absent) {
				t.Errorf("encrypted=%v: screen shows %q", encrypted, absent)
			}
		}
	}
}

func TestCompleteAndUndo(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Buy milk")
	h.key("c")
	if h.serverTask("Buy milk")["completed_at"] == nil {
		t.Fatal("not completed on the server")
	}
	if h.listed("Buy milk") {
		t.Fatal("completed task still listed")
	}
	if !strings.Contains(h.screen(), "Completed “Buy milk”") {
		t.Errorf("no confirmation:\n%s", h.screen())
	}
	h.key("ctrl+z")
	if h.serverTask("Buy milk")["completed_at"] != nil {
		t.Fatal("undo did not reopen the task")
	}
	if !h.listed("Buy milk") {
		t.Fatal("reopened task not listed")
	}
}

func TestRapidCompleteMovesDown(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Standup notes")
	first := h.selectedTitle()
	h.key("c")
	second := h.selectedTitle()
	if second == first || second == "" {
		t.Fatalf("selection did not move on: %q", second)
	}
	h.key("c")
	if h.serverTask(second)["completed_at"] == nil && dueDate(h.serverTask(second)) == "2026-12-02" {
		t.Fatalf("second c did not act on %q", second)
	}
}

func TestRecurringCompleteSkipAndUndo(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Water the plants")
	h.key("K")
	if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-03" {
		t.Fatalf("after skip, series due = %s", got)
	}
	h.key("ctrl+z")
	if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-02" {
		t.Fatalf("after undo, series due = %s", got)
	}
	// K skips too.
	h.selectTask("Water the plants")
	h.key("K")
	if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-03" {
		t.Fatalf("after K, series due = %s", got)
	}
	h.key("ctrl+z")
	h.selectTask("Water the plants")
	h.key("c")
	if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-03" {
		t.Fatalf("after complete, series due = %s", got)
	}
	if !strings.Contains(h.screen(), "next Tomorrow") {
		t.Errorf("no next-occurrence note:\n%s", h.screen())
	}
	h.key("ctrl+z")
	// The done record is reopened and shows up again today, titled like its series.
	if !h.listed("Water the plants") {
		t.Fatalf("reopened occurrence not listed:\n%s", h.screen())
	}

	h.selectTask("Buy milk")
	h.key("K")
	if !strings.Contains(h.screen(), "doesn't repeat") {
		t.Errorf("skip on a plain task should explain:\n%s", h.screen())
	}
}

func TestMoveToTomorrowAndToday(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Email Sam about the offsite")
	h.key("t")
	if got := dueDate(h.serverTask("Email Sam about the offsite")); got != "2026-12-03" {
		t.Fatalf("due = %s", got)
	}
	h.key("tab")
	if !strings.Contains(h.screen(), "Dentist appointment") {
		t.Fatalf("upcoming view:\n%s", h.screen())
	}
	// A recurring task moves as a whole: the series itself is due tomorrow.
	h.selectTask("Weekly review")
	h.key("t")
	if got := dueDate(h.serverTask("Weekly review")); got != "2026-12-03" {
		t.Fatalf("series due = %s", got)
	}
	h.selectTask("Renew passport")
	h.key("T")
	if got := dueDate(h.serverTask("Renew passport")); got != "2026-12-02" {
		t.Fatalf("due = %s", got)
	}
	h.selectTask("Plan the trip")
	h.key("s", "fri", "enter")
	if got := dueDate(h.serverTask("Plan the trip")); got != "2026-12-04" {
		t.Fatalf("m fri: due = %s", got)
	}
}

func TestQuickAdd(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.key("q", "Call mom tomorrow 4pm p1 #Home")
		if s := h.screen(); !strings.Contains(s, "→ Call mom") || !strings.Contains(s, "Home") {
			t.Errorf("no preview:\n%s", s)
		}
		h.key("enter")
		task := h.serverTask("Call mom")
		if dueDate(task) != "2026-12-03" || task["priority"] != float64(1) {
			t.Errorf("created %+v", task)
		}
		h.key("q", "Inbox thought", "enter")
		if dueDate(h.serverTask("Inbox thought")) != "2026-12-02" {
			t.Error("a task added in Today without a date should be due today")
		}
		if got := h.selectedTitle(); got != "Inbox thought" {
			t.Errorf("selected %q, want the task just added", got)
		}
		if encrypted {
			for _, w := range h.srv.Writes {
				if strings.Contains(w, "Call mom") || strings.Contains(w, "thought") {
					t.Errorf("plaintext title sent: %s", w)
				}
			}
		}
	}
}

func TestShortcutBarFollowsSelection(t *testing.T) {
	h := newHarness(t, false)
	bar := func() string {
		s := strings.Split(strings.TrimRight(h.screen(), " \n"), "\n")
		return s[len(s)-1]
	}
	h.selectTask("Buy milk") // due today, doesn't repeat
	if b := bar(); strings.Contains(b, " skip") || strings.Contains(b, " today") || !strings.Contains(b, "tomorrow") {
		t.Errorf("plain task due today: %q", b)
	}
	h.selectTask("Water the plants") // repeats
	if b := bar(); !strings.Contains(b, " skip") {
		t.Errorf("repeating task: %q", b)
	}
	h.selectTask("Pay rent") // overdue
	if b := bar(); !strings.Contains(b, " today") || strings.Index(b, " today") > strings.Index(b, " tomorrow") {
		t.Errorf("overdue task: T today goes before t tomorrow: %q", b)
	}
	// In the ? list too, T is above t.
	h.key("?")
	row := func(what string) int {
		for i, l := range strings.Split(h.screen(), "\n") {
			if strings.Contains(l, what) {
				return i
			}
		}
		return -1
	}
	if today, tomorrow := row("T  today"), row("t  tomorrow"); today < 0 || today >= tomorrow {
		t.Errorf("? list: T on row %d, t on row %d:\n%s", today, tomorrow, h.screen())
	}
	h.key("?")
	if strings.Contains(bar(), " undo") {
		t.Error("undo offered with nothing to undo")
	}
}

func TestCompactToggle(t *testing.T) {
	h := newHarness(t, false)
	h.key("V")
	if !h.model().compact {
		t.Fatal("v did not switch to the compact view")
	}
	if !strings.Contains(h.screen(), "Standup notes  ↻ every weekday  09:30") {
		t.Errorf("compact row:\n%s", h.screen())
	}
}

func TestEditPriorityDelete(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Buy milk")
	h.key("f2")
	for range len("Buy milk") {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	h.key("Buy oat milk", "enter")
	h.serverTask("Buy oat milk")
	h.selectTask("Buy oat milk")
	h.key("2")
	if h.serverTask("Buy oat milk")["priority"] != float64(2) {
		t.Fatal("priority not set")
	}
	h.selectTask("Buy oat milk")
	h.key("delete", "n")
	if h.serverTask("Buy oat milk")["deleted_at"] != nil {
		t.Fatal("deleted without confirmation")
	}
	h.key("delete", "y")
	if h.serverTask("Buy oat milk")["deleted_at"] == nil {
		t.Fatal("not deleted")
	}
	h.key("ctrl+z")
	if h.serverTask("Buy oat milk")["deleted_at"] != nil {
		t.Fatal("undo did not restore")
	}
}

func TestMoveToProjectPicker(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Buy milk")
	h.key("#")
	if s := h.screen(); !strings.Contains(s, "#Home") || !strings.Contains(s, "#Work") || !strings.Contains(s, "Inbox") {
		t.Fatalf("picker:\n%s", s)
	}
	h.key("wo")
	if picks := h.model().filteredPicks(); len(picks) != 1 || picks[0].name != "Work" {
		t.Errorf("filter didn't narrow the list: %+v", picks)
	}
	h.key("enter")
	work := h.serverTask("Email Sam about the offsite")["project_id"]
	if got := h.serverTask("Buy milk")["project_id"]; got != work {
		t.Fatalf("project = %v, want %v", got, work)
	}
	if !strings.Contains(h.screen(), "Moved “Buy milk” to #Work") {
		t.Errorf("no confirmation:\n%s", h.screen())
	}
	h.key("ctrl+z")
	if got := h.serverTask("Buy milk")["project_id"]; got != nil {
		t.Fatalf("undo: project = %v", got)
	}

	// Arrow keys choose; esc cancels without a change.
	h.selectTask("Buy milk")
	h.key("#")
	h.send(tea.KeyPressMsg{Code: tea.KeyDown})
	h.key("esc")
	if got := h.serverTask("Buy milk")["project_id"]; got != nil {
		t.Fatalf("esc moved the task to %v", got)
	}
	h.key("#")
	h.send(tea.KeyPressMsg{Code: tea.KeyDown})
	h.key("enter")
	home := h.serverTask("Pay rent")["project_id"]
	if got := h.serverTask("Buy milk")["project_id"]; got != home {
		t.Fatalf("down+enter: project = %v, want Home %v", got, home)
	}
}

func TestFocus(t *testing.T) {
	h := newHarness(t, true)
	id := func(title string) string { i, _ := h.srv.TaskByTitle(title); return i }
	focus := func() string { _, ids := h.srv.Focus(); return ids }

	h.selectTask("Buy milk")
	h.key("f")
	if g := h.groupOf("Buy milk"); g != agenda.FocusKey {
		t.Fatalf("Buy milk in group %q, want the focus:\n%s", g, h.screen())
	}
	if date, ids := h.srv.Focus(); date != "2026-12-02" || ids != id("Buy milk") {
		t.Fatalf("stored focus %q %q", date, ids)
	}
	if s := h.screen(); !strings.Contains(s, "Today’s focus") || !strings.Contains(s, "“Buy milk” is in today’s focus") {
		t.Errorf("screen:\n%s", s)
	}
	// The selection stays in the day's tasks instead of following it.
	if got := h.selectedTitle(); got == "Buy milk" {
		t.Errorf("the selection followed the task into the focus:\n%s", h.screen())
	}
	h.selectTask("Buy milk")
	if s := h.screen(); !strings.Contains(s, "unfocus") {
		t.Errorf("the bar doesn't offer to take it out:\n%s", s)
	}

	// From Upcoming: the focus heads Upcoming too, and the task moves into it.
	h.key("tab")
	if g := h.groupOf("Buy milk"); g != agenda.FocusKey {
		t.Fatalf("Upcoming doesn't start with the focus:\n%s", h.screen())
	}
	h.selectTask("Renew passport")
	h.key("f")
	if g := h.groupOf("Renew passport"); g != agenda.FocusKey {
		t.Fatalf("in Upcoming, Renew passport is in %q", g)
	}
	h.key("shift+tab")
	if g := h.groupOf("Renew passport"); g != agenda.FocusKey {
		t.Fatalf("Renew passport in %q", g)
	}

	// Three at most.
	h.selectTask("Pay rent")
	h.key("f")
	h.selectTask("Standup notes")
	h.key("f")
	if !strings.Contains(h.screen(), "holds 3 tasks") {
		t.Errorf("a fourth wasn't refused:\n%s", h.screen())
	}
	want := id("Buy milk") + "," + id("Renew passport") + "," + id("Pay rent")
	if got := focus(); got != want {
		t.Fatalf("focus = %q, want %q", got, want)
	}

	// f again takes one out; ctrl+z puts it back.
	h.selectTask("Buy milk")
	h.key("f")
	if got := focus(); got != id("Renew passport")+","+id("Pay rent") {
		t.Fatalf("after taking it out: %q", got)
	}
	if g := h.groupOf("Buy milk"); g == agenda.FocusKey {
		t.Fatal("Buy milk still listed in the focus")
	}
	h.key("ctrl+z")
	if got := focus(); got != want {
		t.Fatalf("after undo: %q, want %q", got, want)
	}
	if g := h.groupOf("Buy milk"); g != agenda.FocusKey {
		t.Fatalf("after undo Buy milk is in %q", g)
	}
}

func TestMoveOutOfSectionKeepsSelectionInPlace(t *testing.T) {
	h := newHarness(t, false)
	// The overdue task moves to today; the selection stays where it was and
	// lands on the next task, instead of following the task into Today.
	h.selectTask("Pay rent")
	next := h.model().lines[h.model().cursor+1]
	if next.kind != lineTask {
		next = h.model().lines[h.model().cursor+3] // past the blank line and the next header
	}
	h.key("T")
	if got := h.selectedTitle(); got == "Pay rent" || got != next.task.Title {
		t.Fatalf("selected %q after T, want %q:\n%s", got, next.task.Title, h.screen())
	}
	if g := h.groupOf("Pay rent"); g == "overdue" {
		t.Fatal("Pay rent is still overdue")
	}
	// A task in today's focus stays there whatever its date: the selection stays on it.
	h.selectTask("Buy milk")
	h.key("f")
	h.selectTask("Buy milk")
	h.key("t")
	if got := h.selectedTitle(); got != "Buy milk" {
		t.Fatalf("selected %q after moving a focus task, want it to stay on Buy milk", got)
	}
}

func TestSearch(t *testing.T) {
	h := newHarness(t, true) // titles are decrypted here: searching sends nothing
	writes := len(h.srv.Writes)
	h.selectTask("Standup notes")

	// Typing narrows the list to open tasks, from any view or none.
	h.key("/", "pass")
	if !h.model().searchOn || !h.listed("Renew passport") || h.listed("Buy milk") {
		t.Fatalf("searching “pass”:\n%s", h.screen())
	}
	if h.selectedTitle() != "Renew passport" {
		t.Errorf("best match not selected: %q", h.selectedTitle())
	}
	h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	h.key("zzz")
	if !strings.Contains(h.screen(), "No open task matches") {
		t.Errorf("no empty message:\n%s", h.screen())
	}
	// esc while typing cancels: back to Today, on the task selected before.
	h.key("esc")
	if h.model().searchOn || h.selectedTitle() != "Standup notes" {
		t.Fatalf("after esc: search %v, selected %q", h.model().searchOn, h.selectedTitle())
	}

	// An undated task, in neither view, can be found and acted on.
	h.key("/", "SOMEDAY", "enter")
	if h.selectedTitle() != "Someday idea" || h.model().mode != modeNormal {
		t.Fatalf("selected %q in mode %v:\n%s", h.selectedTitle(), h.model().mode, h.screen())
	}
	h.key("T")
	if due := h.serverTask("Someday idea")["due"]; due == nil {
		t.Fatal("T in the results didn't move the task")
	}
	if h.selectedTitle() != "Someday idea" {
		t.Errorf("selection left the moved result: %q", h.selectedTitle())
	}
	// esc in the results goes to the task where it's now listed: Today.
	h.key("esc")
	if h.model().searchOn || h.model().view != viewToday || h.selectedTitle() != "Someday idea" {
		t.Fatalf("after esc: view %v, selected %q", h.model().view, h.selectedTitle())
	}

	// From Today, a result listed only in Upcoming switches to Upcoming.
	h.key("/", "passport", "enter", "esc")
	if h.model().view != viewUpcoming || h.selectedTitle() != "Renew passport" {
		t.Fatalf("jump: view %v, selected %q", h.model().view, h.selectedTitle())
	}

	for _, w := range h.srv.Writes[writes:] {
		if strings.Contains(w, "pass") || strings.Contains(w, "SOMEDAY") {
			t.Errorf("search text sent: %s", w)
		}
	}
}

// line returns the listed line of the task titled title.
func (h *harness) line(title string) line {
	h.t.Helper()
	for _, l := range h.model().lines {
		if l.kind == lineTask && l.task.Title == title {
			return l
		}
	}
	h.t.Fatalf("task %q not listed:\n%s", title, h.screen())
	return line{}
}

func TestSubtasksNestWithProgress(t *testing.T) {
	h := newHarness(t, true)
	h.key("tab") // Upcoming: Plan the trip and its subtask Book a hotel share Dec 12
	if l := h.line("Plan the trip"); l.depth != 0 {
		t.Fatalf("parent at depth %d", l.depth)
	}
	m := h.model()
	for i, l := range m.lines {
		if l.kind == lineTask && l.task.Title == "Plan the trip" {
			if next := m.lines[i+1]; next.task.Title != "Book a hotel" || next.depth != 1 {
				t.Fatalf("after the parent: %q at depth %d", next.task.Title, next.depth)
			}
		}
	}
	s := h.screen()
	if !strings.Contains(s, "◔ 1/3") {
		t.Errorf("no progress on the parent:\n%s", s)
	}
	if strings.Contains(s, "↳ Plan the trip") {
		t.Errorf("a nested subtask names its parent:\n%s", s)
	}
	// Details list the subtasks, done or not.
	h.selectTask("Plan the trip")
	h.key("enter")
	s = h.screen()
	for _, want := range []string{"1 of 3 done", "○ Book a hotel", "○ Book flights", "✓ Check passport dates"} {
		if !strings.Contains(s, want) {
			t.Errorf("details lack %q:\n%s", want, s)
		}
	}
	// Listed away from its parent, a subtask names it.
	h.key("esc", "/", "hotel", "enter")
	if !strings.Contains(h.screen(), "↳ Plan the trip") {
		t.Errorf("search result doesn't name its parent:\n%s", h.screen())
	}
}

func TestCompleteParentTakesSubtasks(t *testing.T) {
	h := newHarness(t, false)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("c")
	if s := h.screen(); !strings.Contains(s, "Completed “Plan the trip” and 2 subtasks") {
		t.Errorf("no confirmation:\n%s", s)
	}
	for _, title := range []string{"Plan the trip", "Book a hotel", "Book flights"} {
		if h.serverTask(title)["completed_at"] == nil {
			t.Errorf("%s still open", title)
		}
	}
	if h.listed("Book a hotel") {
		t.Error("completed subtask still listed")
	}
	h.key("ctrl+z")
	for _, title := range []string{"Plan the trip", "Book a hotel", "Book flights"} {
		if h.serverTask(title)["completed_at"] != nil {
			t.Errorf("undo left %s completed", title)
		}
	}
	if !h.listed("Book a hotel") {
		t.Error("reopened subtask not listed")
	}
}

func TestLastSubtaskOffersToCompleteParent(t *testing.T) {
	for _, answer := range []string{"enter", "n"} {
		h := newHarness(t, false)
		id, _ := h.srv.TaskByTitle("Book flights")
		if _, err := h.model().st.API.CompleteTask(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		h.key("ctrl+r", "tab")
		h.selectTask("Book a hotel")
		h.key("c")
		if s := h.screen(); !strings.Contains(s, "All subtasks done. Complete “Plan the trip” too?") {
			t.Fatalf("no offer:\n%s", s)
		}
		h.key(answer)
		parentDone := h.serverTask("Plan the trip")["completed_at"] != nil
		if parentDone != (answer == "enter") {
			t.Errorf("answer %s: parent completed = %v", answer, parentDone)
		}
		if h.model().mode != modeNormal {
			t.Errorf("answer %s: still asking", answer)
		}
	}
}

func TestKeptSubtasksAreNotListed(t *testing.T) {
	h := newHarness(t, false)
	// Something completed only the parent: its open subtasks are kept.
	id, _ := h.srv.TaskByTitle("Plan the trip")
	if _, err := h.model().st.API.CompleteTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	h.key("ctrl+r", "tab")
	if h.listed("Book a hotel") {
		t.Error("a kept subtask is listed")
	}
	if c := h.model().counts[viewUpcoming]; c != 3 {
		t.Errorf("upcoming count = %d, want 3", c)
	}
}

func TestAddSubtask(t *testing.T) {
	h := newHarness(t, true)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("a")
	if s := h.screen(); !strings.Contains(s, "+ Subtask of “Plan the trip”") || !strings.Contains(s, "in #Home") {
		t.Fatalf("no subtask prompt:\n%s", s)
	}
	h.key("Pack the bags #Work", "enter")
	trip, _ := h.srv.TaskByTitle("Plan the trip")
	_, home := h.srv.TaskByTitle("Plan the trip")
	got := h.serverTask("Pack the bags")
	if got["parent_id"] != trip || got["project_id"] != home["project_id"] || got["due"] != nil {
		t.Fatalf("created %+v", got)
	}
	if s := h.screen(); !strings.Contains(s, "Added subtask “Pack the bags” to “Plan the trip”") || !strings.Contains(s, "parent’s project") {
		t.Errorf("no confirmation:\n%s", s)
	}
	if !strings.Contains(h.screen(), "◔ 1/4") {
		t.Errorf("progress not updated:\n%s", h.screen())
	}
}

func TestDeleteParentTakesSubtasks(t *testing.T) {
	h := newHarness(t, false)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("delete")
	if s := h.screen(); !strings.Contains(s, "Delete “Plan the trip” and its 3 subtasks?") {
		t.Fatalf("no warning:\n%s", s)
	}
	h.key("y")
	for _, title := range []string{"Plan the trip", "Book a hotel", "Book flights", "Check passport dates"} {
		if h.serverTask(title)["deleted_at"] == nil {
			t.Errorf("%s not deleted", title)
		}
	}
	h.key("ctrl+z")
	if h.serverTask("Book a hotel")["deleted_at"] != nil || !h.listed("Book a hotel") {
		t.Error("undo did not restore the subtask")
	}
}

// titles lists the tasks of group g in the current list, in order.
func (h *harness) titles(g string) []string {
	var out []string
	for _, l := range h.model().lines {
		if l.kind == lineTask && l.group == g {
			out = append(out, l.task.Title)
		}
	}
	return out
}

func TestSubtaskView(t *testing.T) {
	h := newHarness(t, true)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("right")
	if got := strings.Join(h.titles(groupSubOpen), ", "); got != "Book flights, Book a hotel" {
		t.Fatalf("open subtasks = %q:\n%s", got, h.screen())
	}
	if got := strings.Join(h.titles(groupSubDone), ", "); got != "Check passport dates" {
		t.Fatalf("done subtasks = %q", got)
	}
	s := h.screen()
	for _, want := range []string{"Subtasks of “Plan the trip”", "› Plan the trip", "h  or  ←  back", "a  add subtask"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "n  new") || strings.Contains(s, "↳ Plan the trip") {
		t.Errorf("subtask view offers n or names the parent:\n%s", s)
	}
	if h.selectedTitle() != "Book flights" {
		t.Fatalf("selected %q", h.selectedTitle())
	}

	// Task keys act on the selected subtask, which stays in the view.
	h.key("t", "2")
	got := h.serverTask("Book flights")
	if dueDate(got) != "2026-12-03" || got["priority"] != float64(2) {
		t.Fatalf("after t and 2: %+v", got)
	}
	if h.selectedTitle() != "Book flights" || !strings.Contains(h.screen(), "tomorrow") {
		t.Errorf("moved subtask lost or undated:\n%s", h.screen())
	}
	h.key("f2")
	h.key(" now", "enter")
	if h.serverTask("Book flights now") == nil {
		t.Fatal("rename failed")
	}

	// q and # belong to top-level tasks.
	h.key("q")
	if h.model().mode != modeNormal {
		t.Errorf("q opened mode %v in the subtask view", h.model().mode)
	}
	h.key("#")
	if h.model().mode != modeNormal {
		t.Errorf("# opened mode %v in the subtask view", h.model().mode)
	}

	// c completes a subtask into Done; on a done one it reopens; ctrl+z undoes.
	h.selectTask("Book flights now")
	h.key("c")
	if h.serverTask("Book flights now")["completed_at"] == nil || h.groupOf("Book flights now") != groupSubDone {
		t.Fatalf("not completed into Done:\n%s", h.screen())
	}
	h.selectTask("Check passport dates")
	if !strings.Contains(h.screen(), "c  reopen") {
		t.Errorf("bar doesn't offer reopen:\n%s", h.screen())
	}
	h.key("c")
	if h.serverTask("Check passport dates")["completed_at"] != nil || h.groupOf("Check passport dates") != groupSubOpen {
		t.Fatalf("not reopened:\n%s", h.screen())
	}
	h.key("ctrl+z")
	if h.serverTask("Check passport dates")["completed_at"] == nil {
		t.Fatal("undo didn't complete it again")
	}

	// a adds to the task shown, whichever subtask is selected.
	h.key("a", "Pack the bags", "enter")
	trip, _ := h.srv.TaskByTitle("Plan the trip")
	if h.serverTask("Pack the bags")["parent_id"] != trip || h.selectedTitle() != "Pack the bags" {
		t.Fatalf("a added %+v, selected %q", h.serverTask("Pack the bags"), h.selectedTitle())
	}

	// ← goes back with the parent selected.
	h.key("left")
	if len(h.model().sub) != 0 || h.selectedTitle() != "Plan the trip" || h.model().view != viewUpcoming {
		t.Fatalf("after ←: sub %v, selected %q", h.model().sub, h.selectedTitle())
	}
	if !strings.Contains(h.screen(), "◑ 2/4") {
		t.Errorf("progress not updated:\n%s", h.screen())
	}
}

func TestSubtaskViewNeedsSubtasks(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Standup notes")
	if strings.Contains(h.screen(), "→  subtasks") {
		t.Errorf("bar offers subtasks for a task without:\n%s", h.screen())
	}
	h.key("right")
	if len(h.model().sub) != 0 || !strings.Contains(h.screen(), "has no subtasks") {
		t.Errorf("→ on a task without subtasks:\n%s", h.screen())
	}
	// tab still switches view, and leaves the subtask view.
	h.key("tab")
	h.selectTask("Plan the trip")
	if !strings.Contains(h.screen(), "→  subtasks") {
		t.Errorf("bar doesn't offer subtasks:\n%s", h.screen())
	}
	h.key("right", "shift+tab")
	if len(h.model().sub) != 0 || h.model().view != viewToday {
		t.Errorf("shift+tab: sub %v, view %v", h.model().sub, h.model().view)
	}
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("right", "esc")
	if len(h.model().sub) != 0 || h.selectedTitle() != "Plan the trip" {
		t.Errorf("esc: sub %v, selected %q", h.model().sub, h.selectedTitle())
	}
}

func TestSubtaskViewLastSubtaskCompletesParent(t *testing.T) {
	h := newHarness(t, false)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("right", "c", "c")
	if s := h.screen(); !strings.Contains(s, "Complete “Plan the trip” too?") {
		t.Fatalf("no offer:\n%s", s)
	}
	h.key("enter")
	if h.serverTask("Plan the trip")["completed_at"] == nil {
		t.Fatal("parent not completed")
	}
	if len(h.model().sub) != 0 || h.listed("Plan the trip") {
		t.Errorf("still in the subtask view of a completed task:\n%s", h.screen())
	}
}

func TestSubtaskViewCompleteStaysOnOpenSubtasks(t *testing.T) {
	h := newHarness(t, false)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("right")
	// The last open subtask: the next task down is a finished one, under Done.
	h.selectTask("Book a hotel")
	h.key("c")
	if got := h.selectedTitle(); got != "Book flights" {
		t.Fatalf("after c, selected %q in %s; want the open Book flights", got, h.groupOf(got))
	}
	// So a second c completes it, rather than reopening Check passport dates.
	h.key("c")
	if h.serverTask("Book flights")["completed_at"] == nil {
		t.Error("the second c didn't complete Book flights")
	}
	if h.serverTask("Check passport dates")["completed_at"] == nil {
		t.Error("the second c reopened a finished subtask")
	}
}

// A subtask closed as Won't do in OpenTodo is completed and marked skipped.
// Reopening it clears both, and undo sets both again.
func TestReopenASubtaskThatWasWontDo(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		id, _ := h.srv.TaskByTitle("Check passport dates")
		h.srv.SetTaskField(id, "skipped", true)
		h.key("ctrl+r", "tab")
		h.selectTask("Plan the trip")
		h.key("right")
		h.selectTask("Check passport dates")
		h.key("c")
		if s := h.serverTask("Check passport dates"); s["completed_at"] != nil || s["skipped"] != false {
			t.Errorf("reopened: completed_at %v, skipped %v", s["completed_at"], s["skipped"])
		}
		h.key("ctrl+z")
		if s := h.serverTask("Check passport dates"); s["completed_at"] == nil || s["skipped"] != true {
			t.Errorf("undone: completed_at %v, skipped %v", s["completed_at"], s["skipped"])
		}
	}
}

func TestSubtaskViewDoneWhileSavingShowsDone(t *testing.T) {
	h := newHarness(t, false)
	h.key("tab")
	h.selectTask("Plan the trip")
	h.key("right")
	h.selectTask("Book flights")
	h.key("c")
	// A reload that lands while another action runs keeps the pending marks,
	// so a completed subtask can still be marked "✓ done".
	m := h.model()
	id, _ := h.srv.TaskByTitle("Book flights")
	m.pending[id] = pendingRow{kind: effDone, label: "✓ done"}
	m.rebuild()
	h.m = m
	for _, row := range strings.Split(h.screen(), "\n") {
		if strings.Contains(row, "Book flights") && strings.Contains(row, "○") {
			t.Errorf("completed subtask drawn open: %q", strings.TrimSpace(row))
		}
	}
	// Reopening one is what the open circle is for.
	m.pending[id] = pendingRow{kind: effReopen, label: "○ reopening"}
	m.rebuild()
	h.m = m
	if !strings.Contains(h.screen(), "○  Book flights") {
		t.Errorf("subtask being reopened not drawn open:\n%s", h.screen())
	}
}

// records returns the occurrence records of the series titled title, as the
// interface last loaded them.
func (h *harness) records(title string) []api.Task {
	h.t.Helper()
	id, _ := h.srv.TaskByTitle(title)
	var out []api.Task
	for _, t := range h.model().snap.Tasks {
		if t.SeriesID != nil && *t.SeriesID == id {
			out = append(out, t)
		}
	}
	return out
}

func TestMoveRepeatingTaskMovesTheSeries(t *testing.T) {
	h := newHarness(t, true)
	id, _ := h.srv.TaskByTitle("Weekly review") // every week, due Sat Dec 5
	if _, err := h.model().st.API.UpdateTask(context.Background(), id, map[string]any{"deadline": "2026-12-06"}); err != nil {
		t.Fatal(err)
	}
	h.key("ctrl+r", "tab")
	h.selectTask("Weekly review")
	h.key("s", "mon", "enter")
	series := h.serverTask("Weekly review")
	if dueDate(series) != "2026-12-07" || series["deadline"] != "2026-12-08" {
		t.Fatalf("series due %s, deadline %v; want Dec 7 and Dec 8", dueDate(series), series["deadline"])
	}
	if s := h.screen(); !strings.Contains(s, "repeats from there") {
		t.Errorf("no note that the series moved:\n%s", s)
	}
	h.key("ctrl+r")
	if recs := h.records("Weekly review"); len(recs) != 0 {
		t.Fatalf("a move wrote occurrence records: %+v", recs)
	}
	// It repeats from its new day.
	h.selectTask("Weekly review")
	h.key("c")
	if got := dueDate(h.serverTask("Weekly review")); got != "2026-12-14" {
		t.Fatalf("after complete, series due = %s", got)
	}
	h.key("ctrl+z", "ctrl+z") // reopen, then undo the move
	series = h.serverTask("Weekly review")
	if dueDate(series) != "2026-12-05" || series["deadline"] != "2026-12-06" {
		t.Fatalf("after undo, due %s, deadline %v", dueDate(series), series["deadline"])
	}
}

func TestRepeatingTaskCannotMoveOntoATakenDay(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Water the plants") // every day, due today
	h.key("c")                       // today's occurrence is done; the series is due tomorrow
	h.key("tab")
	h.selectTask("Water the plants")
	h.key("T")
	if got := dueDate(h.serverTask("Water the plants")); got != "2026-12-03" {
		t.Fatalf("series moved onto its done day: due %s", got)
	}
	if s := h.screen(); !strings.Contains(s, "that day's occurrence is already done") {
		t.Errorf("no reason given:\n%s", s)
	}
	// The server refuses it too, for a client that didn't check.
	id, _ := h.srv.TaskByTitle("Water the plants")
	_, err := h.model().st.API.UpdateTask(context.Background(), id, map[string]any{"due": map[string]any{"date": "2026-12-02"}})
	if e, ok := err.(*api.Error); !ok || e.Code != "series_date_taken" || takenState(e.Message) != "done" {
		t.Fatalf("server answer: %v", err)
	}
}

func TestStopRepeating(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.selectTask("Standup notes") // every weekday at 09:30, due today
		h.key("?")
		if s := h.screen(); !strings.Contains(s, "stop repeating") {
			t.Errorf("encrypted=%v: not in the list of keys:\n%s", encrypted, s)
		}
		h.key("?")
		h.key("R")
		task := h.serverTask("Standup notes")
		if task["recurrence"] != nil || dueDate(task) != "2026-12-02" || dueTime(task) != "09:30" {
			t.Fatalf("encrypted=%v: after R: %v", encrypted, task)
		}
		if s := h.screen(); !strings.Contains(s, "Stopped the repeat of “Standup notes” · it was every weekday") ||
			strings.Contains(h.rowOf("Standup notes"), "↻") || h.selectedTitle() != "Standup notes" {
			t.Errorf("encrypted=%v: after R:\n%s", encrypted, s)
		}
		h.key("R")
		if s := h.screen(); !strings.Contains(s, "doesn't repeat") {
			t.Errorf("encrypted=%v: R again:\n%s", encrypted, s)
		}
		h.key("ctrl+z")
		if got := h.serverTask("Standup notes")["recurrence"]; got != "every weekday" {
			t.Errorf("encrypted=%v: undo left the rule %v", encrypted, got)
		}

		// Without the rule, completing it finishes it for good.
		h.key("R", "c")
		if task := h.serverTask("Standup notes"); task["completed_at"] == nil || len(h.records("Standup notes")) != 0 {
			t.Errorf("encrypted=%v: completed as a series: %v", encrypted, task)
		}
	}
}

// A series needs a date, so parking it ends the repeat, as OpenTodo does.
func TestParkingEndsTheRepeat(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Standup notes")
	h.key("n")
	task := h.serverTask("Standup notes")
	if task["recurrence"] != nil || task["due"] != nil || task["start"] != "someday" {
		t.Errorf("parked: %v", task)
	}
	if s := h.screen(); !strings.Contains(s, "it no longer repeats every weekday") {
		t.Errorf("not said:\n%s", s)
	}
	h.key("ctrl+z")
	task = h.serverTask("Standup notes")
	if task["recurrence"] != "every weekday" || dueDate(task) != "2026-12-02" || dueTime(task) != "09:30" || task["start"] != nil {
		t.Errorf("after undo: %v", task)
	}
}

func TestStopRepeatingOfSeveral(t *testing.T) {
	h := newHarness(t, false)
	h.mark("Standup notes", "Water the plants", "Buy milk")
	h.key("R")
	for _, title := range []string{"Standup notes", "Water the plants"} {
		if got := h.serverTask(title)["recurrence"]; got != nil {
			t.Errorf("%s still repeats %v", title, got)
		}
	}
	if s := h.screen(); !strings.Contains(s, "Stopped the repeat of 2 tasks") {
		t.Errorf("confirmation:\n%s", s)
	}
	h.key("ctrl+z")
	if a, b := h.serverTask("Standup notes")["recurrence"], h.serverTask("Water the plants")["recurrence"]; a != "every weekday" || b != "every day" {
		t.Errorf("undo left %v and %v", a, b)
	}
}

// An occurrence on its own has no rule to remove, and its series is left alone.
func TestStopRepeatingNeedsTheSeries(t *testing.T) {
	h := newHarness(t, false)
	id, _ := h.srv.TaskByTitle("Water the plants")
	if _, err := h.model().st.API.UpdateOccurrence(context.Background(), id, "2026-12-02", map[string]any{"due": map[string]any{"date": "2026-12-02", "time": "18:00"}}); err != nil {
		t.Fatal(err)
	}
	h.key("ctrl+r")
	h.selectTask("Water the plants") // today's, on its own: the series is due tomorrow
	h.key("R")
	if s := h.screen(); !strings.Contains(s, "one occurrence on its own") || h.srv.Task(id)["recurrence"] != "every day" {
		t.Errorf("after R: %v\n%s", h.srv.Task(id)["recurrence"], s)
	}
}

func TestSingleOccurrenceIsMarked(t *testing.T) {
	h := newHarness(t, true)
	// Another app moved Friday's occurrence of a daily series to Saturday.
	id, _ := h.srv.TaskByTitle("Water the plants")
	if _, err := h.model().st.API.UpdateOccurrence(context.Background(), id, "2026-12-04", map[string]any{"due": map[string]any{"date": "2026-12-05"}}); err != nil {
		t.Fatal(err)
	}
	marker := func() string {
		for _, l := range strings.Split(h.screen(), "\n") {
			if _, after, ok := strings.Cut(l, "Water the plants"); ok {
				return strings.TrimSpace(after)
			}
		}
		return ""
	}
	h.key("ctrl+r")
	if got := marker(); got != "↻ every day" { // the series, due today
		t.Errorf("the series is marked %q:\n%s", got, h.screen())
	}
	h.key("tab")
	if got := marker(); got != "↻¹" { // the occurrence, on Saturday
		t.Fatalf("the moved occurrence is marked %q:\n%s", got, h.screen())
	}
	m := h.model()
	for i, l := range m.lines {
		if l.kind == lineTask && l.task.IsOccurrenceRecord() {
			m.cursor, m.selID = i, l.task.ID
		}
	}
	h.m = m
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "this occurrence only, moved from Fri Dec 4 · the series repeats every day") {
		t.Errorf("details don't explain the occurrence:\n%s", s)
	}
}

func dueTime(t map[string]any) string {
	if d, ok := t["due"].(map[string]any); ok {
		s, _ := d["time"].(string)
		return s
	}
	return ""
}

func TestMoveToADayAndTime(t *testing.T) {
	h := newHarness(t, true)
	move := func(title, expr, date, clock string) {
		t.Helper()
		h.selectTask(title)
		h.key("s", expr, "enter")
		if task := h.serverTask(title); dueDate(task) != date || dueTime(task) != clock {
			t.Errorf("m %s: %s is due %s %q, want %s %q\n%s", expr, title, dueDate(task), dueTime(task), date, clock, h.screen())
		}
	}
	// The prompt shows how the text reads before enter.
	h.selectTask("Buy milk")
	h.key("s", "tomorrow noon")
	if s := h.screen(); !strings.Contains(s, "→ Tomorrow · Thu Dec 3 at 12:00") {
		t.Errorf("no preview:\n%s", s)
	}
	h.key("enter")
	if task := h.serverTask("Buy milk"); dueDate(task) != "2026-12-03" || dueTime(task) != "12:00" {
		t.Fatalf("tomorrow noon: due %s %q", dueDate(task), dueTime(task))
	}
	if s := h.screen(); !strings.Contains(s, "to Tomorrow at 12:00") {
		t.Errorf("no confirmation:\n%s", s)
	}
	h.key("ctrl+z")
	if task := h.serverTask("Buy milk"); dueDate(task) != "2026-12-02" || dueTime(task) != "" {
		t.Fatalf("after undo: due %s %q", dueDate(task), dueTime(task))
	}

	move("Buy milk", "4:30pm", "2026-12-02", "16:30") // a time alone keeps the day
	move("Email Sam about the offsite", "tomorrow 12pm", "2026-12-03", "12:00")
	move("Read chapter 3", "next week 3pm", "2026-12-09", "15:00") // the day from the server's parser
	// A repeating task takes the time as a series, and can lose it.
	move("Standup notes", "10am", "2026-12-02", "10:00")
	move("Standup notes", "no time", "2026-12-02", "")
	h.key("ctrl+r")
	if recs := h.records("Standup notes"); len(recs) != 0 {
		t.Errorf("moving a series' time wrote records: %+v", recs)
	}

	h.key("tab")
	move("Dentist appointment", "fri", "2026-12-04", "14:00") // a day alone keeps the time
	move("Dentist appointment", "fri 14:00", "2026-12-04", "14:00")
	if s := h.screen(); !strings.Contains(s, "is already on fri dec 4 at 14:00") {
		t.Errorf("an unchanged move should say so:\n%s", s)
	}
	// A task overdue or undated takes a time alone as today's.
	h.key("shift+tab")
	move("Pay rent", "9am", "2026-12-02", "09:00")
}

func TestHelpShowsTheVersion(t *testing.T) {
	h := newHarness(t, false)
	m := h.model()
	m.opt.Version = "1.2.3"
	h.m = m
	if strings.Contains(h.screen(), "otclip 1.2.3") {
		t.Fatalf("the version shows outside the help:\n%s", h.screen())
	}
	h.key("?")
	if !strings.Contains(h.screen(), "otclip 1.2.3") {
		t.Fatalf("no version in the help:\n%s", h.screen())
	}
	h.send(tea.WindowSizeMsg{Width: 60, Height: 40}) // the help wraps to two rows of columns
	if !strings.Contains(h.screen(), "otclip 1.2.3") {
		t.Fatalf("no version in the narrow help:\n%s", h.screen())
	}
}

// labelsOf returns the names of the labels the task titled title has on the
// server, in order, as the interface last loaded the labels.
func (h *harness) labelsOf(title string) string {
	h.t.Helper()
	var names []string
	ids, _ := h.serverTask(title)["labels"].([]any)
	for _, id := range ids {
		names = append(names, h.model().snap.Labels[id.(string)].Name)
	}
	return strings.Join(names, ",")
}

func TestLabelsAddRemoveAndCreate(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		// The picker lists every label, with the task's own first and ticked.
		h.selectTask("Buy milk")
		h.key("L")
		if s := h.screen(); !strings.Contains(s, "✓ @errands") || !strings.Contains(s, "  @waiting for") {
			t.Fatalf("encrypted %v: picker:\n%s", encrypted, s)
		}
		// enter on a label the task has takes it off.
		h.key("enter")
		if got := h.labelsOf("Buy milk"); got != "" {
			t.Fatalf("after removing: %q", got)
		}
		if s := h.screen(); !strings.Contains(s, "Removed @errands from “Buy milk”") {
			t.Errorf("no confirmation:\n%s", s)
		}
		h.key("ctrl+z")
		if got := h.labelsOf("Buy milk"); got != "errands" {
			t.Fatalf("after undo: %q", got)
		}
		// Typing filters; enter adds the label chosen.
		h.selectTask("Buy milk")
		h.key("L", "wait", "enter")
		if got := h.labelsOf("Buy milk"); got != "errands,waiting for" {
			t.Fatalf("after adding: %q", got)
		}
		// A name no label has offers to create it, here on a task without labels.
		h.selectTask("Read chapter 3")
		h.key("L", "@Book Club")
		if s := h.screen(); !strings.Contains(s, "+ create @Book Club") {
			t.Fatalf("no create choice:\n%s", s)
		}
		h.key("enter")
		if got := h.labelsOf("Read chapter 3"); got != "Book Club" {
			t.Fatalf("after creating: %q\n%s", got, h.screen())
		}
		if s := h.screen(); !strings.Contains(s, "@Book Club") || !strings.Contains(s, "Added the new label @Book Club") {
			t.Errorf("new label not shown:\n%s", s)
		}
		// The same name in another case is the same label, not a new one.
		h.selectTask("Buy milk")
		h.key("L", "book-club")
		if s := h.screen(); strings.Contains(s, "+ create") || !strings.Contains(s, "@Book Club") {
			t.Errorf("offers to create a label that exists:\n%s", s)
		}
		h.key("enter")
		if got := h.labelsOf("Buy milk"); got != "errands,waiting for,Book Club" {
			t.Fatalf("after adding the created label: %q", got)
		}
		if n := len(h.model().snap.Labels); n != 3 {
			t.Errorf("%d labels, want 3", n)
		}
		// esc changes nothing.
		h.key("L", "esc")
		if got := h.labelsOf("Buy milk"); got != "errands,waiting for,Book Club" {
			t.Fatalf("after esc: %q", got)
		}
	}
}

func TestSearchByLabel(t *testing.T) {
	h := newHarness(t, true)
	h.key("/", "@err")
	// While the label is typed, its matches are named and their tasks listed.
	if s := h.screen(); !strings.Contains(s, "/ Search  @err") || !strings.Contains(s, "          @errands") {
		t.Errorf("no label hint:\n%s", s)
	}
	if got := h.titles(agenda.SearchKey); strings.Join(got, ",") != "Buy milk,Water the plants" && strings.Join(got, ",") != "Water the plants,Buy milk" {
		t.Fatalf("@err lists %v:\n%s", got, h.screen())
	}
	h.key("ands milk")
	if got := h.titles(agenda.SearchKey); len(got) != 1 || got[0] != "Buy milk" {
		t.Fatalf("@errands milk lists %v", got)
	}
	h.key("esc")
	h.key("/", "@nope")
	if s := h.screen(); !strings.Contains(s, "no label starts with @nope") || !strings.Contains(s, "No open task matches") {
		t.Errorf("an unknown label should say so:\n%s", s)
	}
	h.key("esc")
	// A label with a space is typed with a dash, and found once a task has it.
	h.key("/", "@waiting-for", "enter")
	if h.model().searchOn {
		t.Fatalf("a label on no task kept the search open:\n%s", h.screen())
	}
	h.selectTask("Buy milk")
	h.key("L", "wait", "enter")
	h.key("/", "@waiting-for", "enter")
	if h.selectedTitle() != "Buy milk" {
		t.Fatalf("selected %q:\n%s", h.selectedTitle(), h.screen())
	}
	// Taking the label off in the results takes the task out of them.
	h.key("L", "wait", "enter")
	if h.listed("Buy milk") {
		t.Errorf("still listed without its label:\n%s", h.screen())
	}
}

func TestSearchByProject(t *testing.T) {
	h := newHarness(t, true)
	h.key("/", "#")
	// While the project is typed, its matches are named and their tasks listed.
	if s := h.screen(); !strings.Contains(s, "          #Inbox  #Home  #Work  #Family") {
		t.Errorf("no project hint:\n%s", s)
	}
	h.key("wo")
	if s := h.screen(); !strings.Contains(s, "          #Work") || strings.Contains(s, "#Home  ") {
		t.Errorf("hint for #wo:\n%s", s)
	}
	if got := strings.Join(h.titles(agenda.SearchKey), ","); got != "Standup notes,Email Sam about the offsite,Weekly review" {
		t.Fatalf("#wo lists %s:\n%s", got, h.screen())
	}
	h.key("rk review")
	if got := h.titles(agenda.SearchKey); len(got) != 1 || got[0] != "Weekly review" {
		t.Fatalf("#work review lists %v", got)
	}
	h.key("esc")
	// A project's subtasks are its tasks too, and so are undated ones.
	h.key("/", "#home")
	for _, title := range []string{"Pay rent", "Renew passport", "Plan the trip", "Book flights", "Book a hotel"} {
		if !h.listed(title) {
			t.Errorf("#home doesn't list %q:\n%s", title, h.screen())
		}
	}
	if h.listed("Check passport dates") || h.listed("Buy milk") {
		t.Errorf("#home lists a done task or one of the Inbox:\n%s", h.screen())
	}
	h.key("esc")
	h.key("/", "#inbox @errands")
	if got := strings.Join(h.titles(agenda.SearchKey), ","); got != "Water the plants,Buy milk" {
		t.Fatalf("#inbox @errands lists %s", got)
	}
	h.key("esc")
	h.key("/", "#nope")
	if s := h.screen(); !strings.Contains(s, "no project starts with #nope") || !strings.Contains(s, "No open task matches") {
		t.Errorf("an unknown project should say so:\n%s", s)
	}
	h.key("esc")
	// Moving a result to another project takes it out of the results.
	h.key("/", "#work review", "enter")
	h.key("#", "home", "enter")
	if h.listed("Weekly review") {
		t.Errorf("still listed after leaving the project:\n%s", h.screen())
	}
}

// notesOf returns the notes of the task titled title as the interface last
// loaded them, decrypted.
func (h *harness) notesOf(title string) string {
	h.t.Helper()
	id, _ := h.srv.TaskByTitle(title)
	return h.model().byID[id].Description
}

func TestNotesAddEditAndRemove(t *testing.T) {
	for i, encrypted := range []bool{false, true} {
		// Each way to start a new line, in turn.
		newLine := []tea.KeyPressMsg{{Code: 'j', Mod: tea.ModCtrl}, {Code: tea.KeyEnter, Mod: tea.ModAlt}}[i]
		h := newHarness(t, encrypted)
		// A task without notes gets some; the row then says it has notes.
		if l := h.rowOf("Buy milk"); strings.Contains(l, "≡") {
			t.Fatalf("marked as having notes before it has any:\n%s", l)
		}
		h.selectTask("Buy milk")
		h.key("N")
		if s := h.screen(); !strings.Contains(s, "✎ Notes of “Buy milk”") || !strings.Contains(s, "notes for this task") {
			t.Fatalf("no notes editor:\n%s", s)
		}
		h.key("Oat, not soy.")
		h.send(newLine)
		h.key("Two cartons.", "enter")
		if got := h.notesOf("Buy milk"); got != "Oat, not soy.\nTwo cartons." {
			t.Fatalf("encrypted %v: notes = %q\n%s", encrypted, got, h.screen())
		}
		if s := h.screen(); !strings.Contains(s, "Added notes to “Buy milk”") {
			t.Errorf("no confirmation:\n%s", s)
		}
		if l := h.rowOf("Buy milk"); !strings.Contains(l, "≡") {
			t.Errorf("not marked as having notes:\n%s", l)
		}
		if stored, _ := h.serverTask("Buy milk")["description"].(string); encrypted == strings.Contains(stored, "Oat") {
			t.Errorf("encrypted %v, but the server holds %q", encrypted, stored)
		}
		// The details show them.
		h.selectTask("Buy milk")
		h.key("enter")
		if s := h.screen(); !strings.Contains(s, "Oat, not soy.") || !strings.Contains(s, "Two cartons.") {
			t.Errorf("details don't show the notes:\n%s", s)
		}
		h.key("enter")

		// Editing starts from the notes there are, with the cursor at the end.
		h.selectTask("Email Sam about the offsite")
		h.key("N")
		if s := h.screen(); !strings.Contains(s, "Dates, budget and who is presenting.") {
			t.Fatalf("the editor doesn't hold the notes:\n%s", s)
		}
		h.key(" Ask about parking.", "enter")
		want := "Dates, budget and who is presenting. Ask about parking."
		if got := h.notesOf("Email Sam about the offsite"); got != want {
			t.Fatalf("after editing: %q", got)
		}
		if s := h.screen(); !strings.Contains(s, "Saved the notes of") {
			t.Errorf("no confirmation:\n%s", s)
		}
		h.key("ctrl+z")
		if got := h.notesOf("Email Sam about the offsite"); got != "Dates, budget and who is presenting." {
			t.Fatalf("after undo: %q", got)
		}

		// esc changes nothing, and neither does saving them unchanged.
		writes := len(h.srv.Writes)
		h.selectTask("Buy milk")
		h.key("N", "more", "esc")
		h.key("N", "enter")
		if got := h.notesOf("Buy milk"); got != "Oat, not soy.\nTwo cartons." || len(h.srv.Writes) != writes {
			t.Fatalf("after esc and an unchanged save: %q, %d writes", got, len(h.srv.Writes)-writes)
		}

		// Saving them empty removes them.
		h.key("N")
		for range "Oat, not soy.\nTwo cartons." {
			h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		h.key("enter")
		if got := h.notesOf("Buy milk"); got != "" {
			t.Fatalf("after emptying: %q", got)
		}
		if s := h.screen(); !strings.Contains(s, "Removed the notes of “Buy milk”") {
			t.Errorf("no confirmation:\n%s", s)
		}
		if l := h.rowOf("Buy milk"); strings.Contains(l, "≡") {
			t.Errorf("still marked as having notes:\n%s", l)
		}
	}
}

func TestNotesCanBeLongAndPasted(t *testing.T) {
	h := newHarness(t, true)
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("Line %d of the minutes.", i))
	}
	long := strings.Join(lines, "\n")
	h.selectTask("Buy milk")
	h.key("N")
	h.send(tea.PasteMsg{Content: long})
	h.key("enter")
	if got := h.notesOf("Buy milk"); got != long {
		t.Fatalf("pasted %d lines, saved %d:\n%s", len(lines), strings.Count(got, "\n")+1, got)
	}
	// Editing long notes keeps all of them.
	h.selectTask("Buy milk")
	h.key("N", " Done.", "enter")
	if got := h.notesOf("Buy milk"); got != long+" Done." {
		t.Fatalf("after editing, %d lines:\n%s", strings.Count(got, "\n")+1, got)
	}
}

// rowOf returns the screen lines of the task titled title: its name and the
// line under it.
func (h *harness) rowOf(title string) string {
	h.t.Helper()
	lines := strings.Split(h.screen(), "\n")
	for i, l := range lines {
		if strings.Contains(l, title) && i+1 < len(lines) {
			return l + "\n" + lines[i+1]
		}
	}
	h.t.Fatalf("task %q not on screen:\n%s", title, h.screen())
	return ""
}

func TestNotesNewLineKeyFollowsTheTerminal(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Buy milk")
	// A terminal that can't tell shift+enter from enter is offered alt+enter.
	h.key("N")
	if s := h.screen(); !strings.Contains(s, "alt+enter  new line (or ctrl+j)") || strings.Contains(s, "shift+enter") {
		t.Fatalf("hint without keyboard enhancements:\n%s", s)
	}
	h.key("esc")
	// One that can is offered shift+enter, and it starts a new line.
	h.send(tea.KeyboardEnhancementsMsg{Flags: 1})
	h.key("N")
	if s := h.screen(); !strings.Contains(s, "shift+enter  new line") || strings.Contains(s, "alt+enter") {
		t.Fatalf("hint with keyboard enhancements:\n%s", s)
	}
	h.key("One")
	h.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	h.key("Two", "enter")
	if got := h.notesOf("Buy milk"); got != "One\nTwo" {
		t.Fatalf("notes = %q", got)
	}
}

// An undo the server refuses is kept, so ctrl+z can try it again.
func TestFailedUndoCanBeTriedAgain(t *testing.T) {
	h := newHarness(t, false)
	h.selectTask("Buy milk")
	h.key("c")
	h.srv.FailWrites(1)
	h.key("ctrl+z")
	if h.serverTask("Buy milk")["completed_at"] == nil {
		t.Fatal("the failed undo reopened the task")
	}
	if !strings.Contains(h.screen(), "ctrl+z tries again") {
		t.Errorf("no error, or no hint to try again:\n%s", h.screen())
	}
	h.key("ctrl+z")
	if h.serverTask("Buy milk")["completed_at"] != nil {
		t.Fatal("the second ctrl+z didn't reopen the task")
	}
}

func TestRepeatRuleOnTheRow(t *testing.T) {
	h := newHarness(t, true)
	row := func(title string) string {
		for _, l := range strings.Split(h.screen(), "\n") {
			if strings.Contains(l, title) {
				return strings.TrimSpace(l)
			}
		}
		return ""
	}
	if got := row("Standup notes"); !strings.HasSuffix(got, "↻ every weekday  09:30") {
		t.Errorf("row %q, want the rule between ↻ and the time", got)
	}
	// A long rule is shortened on the row.
	id, _ := h.srv.TaskByTitle("Water the plants")
	rule := "every 2 weeks on mon, wed, fri until 2027-06-30"
	if _, err := h.model().st.API.UpdateTask(context.Background(), id, map[string]any{"recurrence": rule}); err != nil {
		t.Fatal(err)
	}
	h.key("ctrl+r")
	if got := row("Water the plants"); !strings.HasSuffix(got, "↻ every 2 weeks on mon, w…") {
		t.Errorf("row %q, want the rule cut to %d cells", got, maxRuleWidth)
	}
	// On a narrow screen the title comes first: only ↻ is left.
	h.send(tea.WindowSizeMsg{Width: 44, Height: 40})
	if got := row("Water the plants"); !strings.HasSuffix(got, "↻") {
		t.Errorf("narrow row %q, want just ↻", got)
	}
	if got := row("Water the plants"); strings.Contains(got, "every") {
		t.Errorf("narrow row %q still shows the rule", got)
	}
}
