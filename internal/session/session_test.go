package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

var ctx = context.Background()

// offline is what the network looks like without a connection.
var offline = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

func serve(t *testing.T, opt fakeserver.Options) *fakeserver.Server {
	t.Helper()
	srv, err := fakeserver.New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv
}

// device is one installation of otclip, whose clock is the server's.
type device struct {
	*Session
	t    *testing.T
	srv  *fakeserver.Server
	path string
}

func open(t *testing.T, srv *fakeserver.Server, path string) *device {
	t.Helper()
	c, err := api.New(srv.URL, fakeserver.Token, "test")
	if err != nil {
		t.Fatal(err)
	}
	dev, err := pushsync.Open(c, path, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dev.SetClock(func() int64 { return time.Now().Add(srv.ClockAhead).UnixMilli() })
	s, err := Open(c, dev, path, srv.URL, "u1")
	if err != nil {
		t.Fatal(err)
	}
	return &device{s, t, srv, path}
}

// install is a new device that has read the history.
func install(t *testing.T, srv *fakeserver.Server) *device {
	t.Helper()
	d := open(t, srv, filepath.Join(t.TempDir(), "device.json"))
	d.sync()
	return d
}

func (d *device) must(note string, err error) {
	d.t.Helper()
	if err != nil || note != "" {
		d.t.Fatalf("note %q, error %v", note, err)
	}
}

func (d *device) sync()                       { d.t.Helper(); d.must("", d.Sync(ctx)) }
func (d *device) tick()                       { d.t.Helper(); d.must("", d.Tick(ctx)) }
func (d *device) rev() string                 { return d.State().Rev }
func (d *device) pass(by time.Duration)       { d.srv.ClockAhead += by }
func (d *device) prefs(fields map[string]any) { d.t.Helper(); d.must("", d.SetPrefs(ctx, fields)) }

func (d *device) start(task string) *Replaced {
	d.t.Helper()
	replaced, note, err := d.Start(ctx, d.rev(), task, 0)
	d.must(note, err)
	return replaced
}

func (d *device) want(what string, phase timer.Phase, task string) State {
	d.t.Helper()
	st := d.State()
	if st.Phase != phase || st.Task != task {
		d.t.Fatalf("%s: %q on %q, want %q on %q: %+v", what, st.Phase, st.Task, phase, task, st)
	}
	return st
}

// millis is a moment in an entry of the fake server, or 0 for none.
func millis(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}

// entry is the nth newest time entry on the server.
func (d *device) entry(n int) (task string, started, ended int64) {
	d.t.Helper()
	all := d.srv.Entries()
	if n >= len(all) {
		d.t.Fatalf("there are only %d time entries", len(all))
	}
	task, _ = all[n]["taskId"].(string)
	return task, millis(all[n]["startedAt"]), millis(all[n]["endedAt"])
}

// about reports whether two moments are the same, but for the time a test takes.
func about(a, b int64) bool { return a-b < 5000 && b-a < 5000 }

// shared is the record on the server.
func shared(t *testing.T, srv *fakeserver.Server) timer.Session {
	t.Helper()
	text, _ := srv.Pref(timer.FieldRun).(string)
	s, err := timer.ParseRecord(text)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// exchanges are the bodies of the exchanges that wrote something.
func exchanges(srv *fakeserver.Server) []api.SyncRequest {
	var out []api.SyncRequest
	for _, w := range srv.Writes {
		var req api.SyncRequest
		if _ = json.Unmarshal([]byte(w[strings.Index(w, "{"):]), &req); len(req.Ops) > 0 {
			out = append(out, req)
		}
	}
	return out
}

func TestStartIsOneExchange(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	if !d.State().None() || !d.Known() || d.Reading() {
		t.Fatalf("a new account: %+v", d.State())
	}
	// Plain time tracking, begun on another device.
	before := d.Now() - 60_000
	srv.WriteAs("phone", "time_entry", "plain", "started_at", before, before)

	if replaced := d.start("a"); replaced != nil {
		t.Error("there was nothing to replace")
	}
	sent := exchanges(srv)
	if len(sent) != 1 {
		t.Fatalf("%d exchanges", len(sent))
	}
	st := d.want("started", timer.Work, "a")
	fields := map[string]string{}
	var order []string
	for _, op := range sent[0].Ops {
		if !slices.Contains(order, op.EntityID) {
			order = append(order, op.EntityID)
		}
		if op.EntityID == st.Entry {
			fields[op.Field] = string(op.Value)
		}
	}
	if !slices.Equal(order, []string{"plain", st.Entry, "me"}) {
		t.Errorf("written in the order %v", order)
	}
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	end, _ := st.EndsAt()
	if want := map[string]string{"task_id": `"a"`, "user_id": `"u1"`, "started_at": js(st.Run.Since), "ended_at": "null",
		"device_id": js(sent[0].Device), "created_at": fields["created_at"], "deleted_at": "null",
		"focus_mode": `"pomodoro"`, "focus_session": "1", "planned_end_at": js(end)}; !maps.Equal(fields, want) {
		t.Errorf("entry %v\nwant  %v", fields, want)
	}
	if _, _, ended := d.entry(1); ended != st.Run.Since {
		t.Errorf("the entry before ended at %d, not at %d", ended, st.Run.Since)
	}
	if shared(t, srv) != st.Session || !st.Here || end-st.Run.Since != 25*60_000 {
		t.Errorf("shared %+v\nheld   %+v", shared(t, srv), st)
	}

	// Again on the same task: nothing, running or paused.
	d.start("a")
	d.must(d.Toggle(ctx, d.rev()))
	d.start("a")
	if n := len(exchanges(srv)); n != 2 || d.want("still paused", timer.Work, "a").Running() {
		t.Errorf("%d exchanges", n)
	}
}

func TestTwoDevicesShareASession(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	one, two := install(t, srv), install(t, srv)
	one.start("a")
	seen := one.rev()
	two.sync()
	if st := two.State(); st.Session != one.State().Session || st.Here || !one.State().Here {
		t.Errorf("two sees %+v", st)
	}

	two.pass(5 * time.Minute)
	two.must(two.Toggle(ctx, seen))
	if _, started, ended := two.entry(0); !about(ended-started, 5*60_000) {
		t.Errorf("paused after %d ms", ended-started)
	}

	// One's screen still shows the work. It isn't that session anymore.
	writes := len(exchanges(srv))
	for what, act := range map[string]func() error{
		"toggle":  func() error { _, err := one.Toggle(ctx, seen); return err },
		"stop":    func() error { _, err := one.Stop(ctx, seen); return err },
		"break":   func() error { _, err := one.Break(ctx, seen); return err },
		"next":    func() error { _, err := one.Next(ctx, seen, "b"); return err },
		"extend":  func() error { _, err := one.Extend(ctx, seen, 5); return err },
		"start":   func() error { _, _, err := one.Start(ctx, seen, "b", 0); return err },
		"nothing": func() error { _, err := one.Stop(ctx, ""); return err },
	} {
		if err := act(); !errors.Is(err, ErrMoved) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if st := one.State(); len(exchanges(srv)) != writes || st.Session != two.State().Session || st.Running() || st.Here {
		t.Errorf("one now has %+v", st)
	}

	// Once nothing is under way there, a start is no surprise.
	one.sync()
	seen = one.rev()
	two.must(two.Stop(ctx, two.rev()))
	if _, note, err := one.Start(ctx, seen, "b", 0); err != nil || note != "" {
		t.Errorf("start: %q, %v", note, err)
	}
	two.sync()
	if st := two.want("taken over", timer.Work, "b"); st.Here || !one.State().Here {
		t.Errorf("two has %+v", st)
	}
}

func TestWorkEndsOnTimeAndIsNotWritten(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	one, two := install(t, srv), install(t, srv)
	one.start("a")
	two.sync()
	rev := one.rev()

	one.pass(24 * time.Minute)
	posts := len(srv.Writes)
	one.tick()
	if len(srv.Writes) != posts {
		t.Error("a tick asked the server while nothing was over")
	}
	two.pass(11 * time.Minute) // ten minutes late
	end, _ := one.State().EndsAt()
	two.tick()
	one.tick()
	for _, d := range []*device{one, two} {
		if st := d.want("over", timer.Over, "a"); st.Ended.At != end || st.Ended.Worked != 25*time.Minute || st.Rev != rev {
			t.Errorf("over: %+v", st)
		}
	}
	if _, _, ended := one.entry(0); ended != end {
		t.Errorf("the entry ends at %d, want %d", ended, end)
	}
	if shared(t, srv).Phase != timer.Work {
		t.Error("the end was written")
	}

	// The end is ten minutes ago: too late to go on, but not for a break.
	writes := len(exchanges(srv))
	one.must(one.Extend(ctx, rev, 5))
	one.must(one.Stop(ctx, rev))
	one.must(one.Toggle(ctx, rev))
	if len(exchanges(srv)) != writes || one.rev() != rev {
		t.Error("something was written that doesn't apply")
	}
	one.must(one.Break(ctx, rev))
	if st := one.want("break", timer.Break, "a"); st.BreakKind != timer.Short || st.Entry != "" || len(srv.Entries()) != 1 {
		t.Errorf("break: %+v", st)
	}
	one.must(one.Break(ctx, one.rev()))
	if st := one.want("after it", timer.Over, "a"); st.Number != 2 || st.Ended.Kind != timer.BreakEnded {
		t.Errorf("after the break: %+v", st)
	}
}

func TestExtend(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	d.pass(26 * time.Minute)
	d.must(d.Extend(ctx, d.rev(), 5)) // it settles the end first
	st := d.want("extended", timer.Work, "a")
	if left, _ := st.Left(st.Run.Since); left != 5*time.Minute || st.Number != 1 || len(srv.Entries()) != 2 {
		t.Errorf("extended: %+v", st)
	}
	if _, started, ended := d.entry(1); ended-started != 25*60_000 {
		t.Errorf("the first stretch is %d ms", ended-started)
	}
}

func TestWorkStartsByItselfWhereTheSessionIs(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	one, two := install(t, srv), install(t, srv)
	one.prefs(map[string]any{timer.FieldAutoStart: timer.AutoStart(true, true)})
	one.start("a")
	two.sync()
	seen := one.rev()

	one.pass(25*time.Minute + 5*time.Second)
	one.tick()
	if st := one.want("the break", timer.Break, "a"); !st.Ended.Auto || st.Rev != seen {
		t.Errorf("break: %+v", st)
	}
	one.pass(5 * time.Minute)
	two.tick()
	if st := two.want("two works out", timer.Work, "a"); st.Entry != "" || st.Rev != seen || len(srv.Entries()) != 1 {
		t.Errorf("the silent device wrote: %+v", st)
	}
	one.tick()
	st := one.want("the work", timer.Work, "a")
	if task, started, ended := one.entry(0); len(srv.Entries()) != 2 || task != "a" || started != st.Run.Since || ended != 0 {
		t.Errorf("its entry: %s from %d to %d", task, started, ended)
	}
	if st.Rev == seen || st.Number != 2 || shared(t, srv) != st.Session {
		t.Errorf("work: %+v", st)
	}
	two.sync()
	if two.State().Session != st.Session {
		t.Errorf("two has %+v", two.State())
	}

	// The user still sees the rev before, and it is the same session to them.
	one.must(one.Toggle(ctx, seen))
	if one.want("paused", timer.Work, "a").Running() {
		t.Error("it still runs")
	}
	if _, err := one.Toggle(ctx, seen); !errors.Is(err, ErrMoved) {
		t.Errorf("after a write of the user: %v", err)
	}
}

func TestNobodyThereToWork(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.prefs(map[string]any{timer.FieldAutoStart: "both"})
	d.start("a")
	rev := d.rev()
	d.pass(33 * time.Minute)
	d.sync()
	if st := d.want("three minutes late", timer.Over, "a"); st.Ended.Kind != timer.BreakEnded || st.Rev != rev || len(srv.Entries()) != 1 {
		t.Errorf("late: %+v", st)
	}
}

func TestBreakKeyAsTheBreakBeginsByItself(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.prefs(map[string]any{timer.FieldAutoStart: "breaks"})
	d.start("a")
	d.pass(25*time.Minute + time.Second)
	d.must(d.Break(ctx, d.rev())) // seen: the last second of work
	d.want("the user's break", timer.Break, "a")
	d.must(d.Break(ctx, d.rev()))
	d.want("ended", timer.Over, "a")
}

func TestWithoutAConnection(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	before := d.State()
	for what, act := range map[string]func() (string, error){
		"toggle": func() (string, error) { return d.Toggle(offline, d.rev()) },
		"start":  func() (string, error) { _, note, err := d.Start(offline, d.rev(), "b", 0); return note, err },
		"done":   func() (string, error) { return d.TaskDone(offline, "a", "b", true) },
	} {
		if _, err := act(); err == nil || d.State() != before {
			t.Errorf("%s: %v, %+v", what, err, d.State())
		}
	}

	// The end is noticed here at once, and told when the server is back.
	end, _ := before.EndsAt()
	d.pass(26 * time.Minute)
	if err := d.Tick(offline); err == nil {
		t.Error("a tick without a connection says nothing")
	}
	if st := d.want("over", timer.Over, "a"); st.Ended.At != end {
		t.Errorf("over: %+v", st)
	}
	d.pass(time.Hour)
	d.sync()
	if _, _, ended := d.entry(0); ended != end {
		t.Errorf("the entry ends at %d, want %d", ended, end)
	}
}

func TestTheExchangeOfAnActionFails(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	before := d.State()
	srv.BeforePull = func() { srv.FailWrites(1) } // the read works, and the write after it doesn't
	if _, err := d.Stop(ctx, d.rev()); err == nil {
		t.Error("no error")
	}
	srv.BeforePull = nil
	if d.State() != before || shared(t, srv) != before.Session {
		t.Errorf("it is now %+v", d.State())
	}
	d.must(d.Stop(ctx, d.rev()))
}

func TestWorkThatStartedByItselfWithoutAConnection(t *testing.T) {
	for _, c := range []struct {
		name    string
		away    time.Duration // after the start
		entries int
		phase   timer.Phase
	}{
		{"back while it runs", 10 * time.Minute, 2, timer.Work},
		{"back after its end", 27 * time.Minute, 2, timer.Over},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := serve(t, fakeserver.Options{})
			d := install(t, srv)
			d.prefs(map[string]any{timer.FieldAutoStart: "work"})
			d.start("a")
			d.pass(time.Minute)
			d.must(d.Break(ctx, d.rev()))
			seen := d.rev()
			d.pass(5*time.Minute + time.Second)
			_ = d.Tick(offline)
			start := d.want("on its own", timer.Work, "a").Run.Since
			if len(srv.Entries()) != 1 {
				t.Fatal("something reached the server")
			}

			d.pass(c.away)
			_ = d.Tick(offline)
			d.sync()
			d.want("back", c.phase, "a")
			_, started, ended := d.entry(0)
			if len(srv.Entries()) != c.entries || started != start {
				t.Errorf("%d entries, the last from %d, want %d", len(srv.Entries()), started, start)
			}
			if c.phase == timer.Over && ended != start+25*60_000 || c.phase == timer.Work && ended != 0 {
				t.Errorf("ends at %d", ended)
			}
			d.sync()
			if len(srv.Entries()) != c.entries {
				t.Error("it was logged twice")
			}
			d.must(d.Next(ctx, seen, "b")) // the same session to the user
		})
	}
}

func TestAnotherDeviceTakesOverWhileOffline(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	one, two := install(t, srv), install(t, srv)
	one.prefs(map[string]any{timer.FieldAutoStart: "work"})
	one.start("a")
	one.must(one.Break(ctx, one.rev()))
	one.pass(5*time.Minute + time.Second)
	_ = one.Tick(offline)
	one.want("on its own", timer.Work, "a")
	two.sync()
	two.start("b")
	one.sync()
	if st := one.want("two's session", timer.Work, "b"); st.Here || len(srv.Entries()) != 2 {
		t.Errorf("%d entries, %+v", len(srv.Entries()), st)
	}
}

func TestRefusedEntry(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	srv.RefuseEntries(true)
	note, err := d.Toggle(ctx, d.rev())
	if err != nil || note != "the time before may not be logged correctly (forbidden)" {
		t.Errorf("pause: %q, %v", note, err)
	}
	note, err = d.Toggle(ctx, d.rev())
	if err != nil || note != "its time isn't being logged: OpenTodo refused the time entry (forbidden)" {
		t.Errorf("resume: %q, %v", note, err)
	}
	st := d.want("without an entry", timer.Work, "a")
	if st.Entry != "" || !st.Running() || shared(t, srv) != st.Session {
		t.Errorf("held   %+v\nshared %+v", st, shared(t, srv))
	}
	srv.RefuseEntries(false)
	writes := len(exchanges(srv))
	d.sync()
	if !d.State().Running() || len(exchanges(srv)) != writes {
		t.Errorf("then %+v", d.State())
	}
	d.must(d.Stop(ctx, d.rev()))
}

// failSecondWrite makes the server fail the second exchange that writes, and
// only that one.
func failSecondWrite(srv *fakeserver.Server) {
	handler, writes := srv.Config.Handler, 0
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req api.SyncRequest
		if _ = json.Unmarshal(body, &req); len(req.Ops) > 0 {
			if writes++; writes == 2 {
				http.Error(w, "", http.StatusServiceUnavailable)
				return
			}
		}
		handler.ServeHTTP(w, r)
	})
}

func TestRefusedEntryAndThenNoConnection(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	failSecondWrite(srv)
	srv.RefuseEntries(true)
	d := install(t, srv)
	if _, note, err := d.Start(ctx, "", "a", 0); err != nil || note == "" {
		t.Fatalf("start: %q, %v", note, err)
	}
	seen := d.rev()
	if shared(t, srv).Entry == "" || d.State().Entry != "" {
		t.Fatal("the record without the entry got through")
	}
	d.sync()
	if st := d.State(); !st.Running() || shared(t, srv) != st.Session || st.Entry != "" {
		t.Errorf("held   %+v\nshared %+v", st, shared(t, srv))
	}
	d.must(d.Stop(ctx, seen))
}

func TestRefusedRecordAndThenNoConnection(t *testing.T) {
	srv := serve(t, fakeserver.Options{Old: true})
	failSecondWrite(srv)
	d := install(t, srv)
	if _, _, err := d.Start(ctx, "", "a", 0); err == nil {
		t.Fatal("no error")
	}
	if _, _, ended := d.entry(0); ended != 0 {
		t.Fatal("the new entry was taken back already")
	}
	d.sync()
	sent := exchanges(srv)
	last := sent[len(sent)-1].Ops
	if _, _, ended := d.entry(0); ended == 0 || !slices.ContainsFunc(last, func(op api.Op) bool { return op.Field == "deleted_at" }) {
		t.Errorf("the new entry stays: %+v", last)
	}
}

func TestOwedEndIsLetGoWhenRefused(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	d.pass(26 * time.Minute)
	srv.RefuseEntries(true)
	d.tick()
	posts := len(exchanges(srv))
	d.sync()
	if len(exchanges(srv)) != posts {
		t.Error("it asks again")
	}
}

func TestServerWithoutAFocusTimer(t *testing.T) {
	srv := serve(t, fakeserver.Options{Old: true})
	srv.WriteAs("phone", "time_entry", "plain", "started_at", 1000, 1000)
	d := install(t, srv)
	_, _, err := d.Start(ctx, "", "a", 0)
	if err == nil || err.Error() != "the focus timer needs OpenTodo 1.20 or newer" {
		t.Errorf("start: %v", err)
	}
	if !d.State().None() {
		t.Errorf("there is a session: %+v", d.State())
	}
	last := exchanges(srv)[1].Ops
	deleted := slices.ContainsFunc(last, func(op api.Op) bool { return op.Field == "deleted_at" && string(op.Value) != "null" })
	if _, _, ended := d.entry(0); ended == 0 || !deleted {
		t.Errorf("the new entry stays: %+v", last)
	}
	if _, _, ended := d.entry(1); ended != 0 {
		t.Error("the time tracking that ran was stopped")
	}
	if err := d.SetPrefs(ctx, map[string]any{timer.FieldSound: "on"}); err == nil || !strings.Contains(err.Error(), MinVersion) {
		t.Errorf("settings: %v", err)
	}
}

func TestReadOnlyToken(t *testing.T) {
	srv := serve(t, fakeserver.Options{Scope: "read"})
	d := open(t, srv, filepath.Join(t.TempDir(), "device.json"))
	const want = "the focus timer needs an API token with Full access"
	if err := d.Sync(ctx); err == nil || err.Error() != want {
		t.Errorf("sync: %v", err)
	}
	if _, _, err := d.Start(ctx, "", "a", 0); err == nil || err.Error() != want {
		t.Errorf("start: %v", err)
	}
	if d.Known() || d.Reading() {
		t.Error("nothing was read")
	}
}

func TestExplain(t *testing.T) {
	if err := explain(&api.Error{Status: 403, Code: "token_restricted"}); !strings.Contains(err.Error(), "use one for the whole account") {
		t.Error(err)
	}
	other := &api.Error{Status: 500}
	if explain(other) != error(other) || explain(nil) != nil {
		t.Error("other errors change")
	}
}

func TestEntryStoppedElsewhere(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	first := d.State()
	d.pass(5 * time.Minute)
	srv.WriteAs("phone", "time_entry", first.Entry, "ended_at", d.Now(), d.Now())
	d.sync()
	st := d.want("paused", timer.Work, "a")
	if st.Running() || !st.StoppedElsewhere || st.Rev != first.Rev || !about(st.Elapsed(0).Milliseconds(), 5*60_000) {
		t.Errorf("paused: %+v", st)
	}
	d.must(d.Toggle(ctx, first.Rev))
	if st := d.State(); !st.Running() || st.StoppedElsewhere || st.Entry == first.Entry || len(srv.Entries()) != 2 {
		t.Errorf("resumed: %+v", st)
	}
}

func TestReplacedSessionEndsItsEntry(t *testing.T) {
	// Another program that writes the record, and leaves the entry to us.
	for what, by := range map[string]func(s timer.Session, now int64) timer.Session{
		"paused":  timer.Session.Pause,
		"stopped": timer.Session.Stop,
		"left":    func(s timer.Session, now int64) timer.Session { return s.Move(now, "b") },
	} {
		t.Run(what, func(t *testing.T) {
			srv := serve(t, fakeserver.Options{})
			d := install(t, srv)
			d.start("a")
			at := d.Now() + 5*60_000
			next := by(d.State().Session, at)
			next.Rev, next.Entry = "phone", ""
			d.pass(9 * time.Minute)
			srv.WriteAs("phone", prefsEntity, prefsID, timer.FieldRun, next.Record(), at)
			d.sync()
			if _, _, ended := d.entry(0); ended != at || d.State().Session != next {
				t.Errorf("the entry ends at %d, want %d", ended, at)
			}
		})
	}
}

func TestUnusableRecordChangesNothing(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	before := d.State()
	for i, v := range []any{"{}", `{"v":2}`, 5, nil} {
		srv.WriteAs("phone", prefsEntity, prefsID, timer.FieldRun, v, d.Now()+int64(i))
		d.sync()
		if d.State() != before {
			t.Errorf("%v became %+v", v, d.State())
		}
	}
	// What the user does next wins over it.
	d.must(d.Toggle(ctx, d.rev()))
	if shared(t, srv) != d.State().Session {
		t.Error("the write is older than what was read")
	}
}

func TestRestore(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	d.pass(10 * time.Minute)
	replaced := d.start("b")
	if replaced == nil || replaced.TaskID() != "a" || d.want("on b", timer.Work, "b").Run.Counted != 0 {
		t.Fatalf("replaced %+v", replaced)
	}
	d.pass(3 * time.Minute)
	if err := d.Restore(ctx, replaced); err != nil {
		t.Fatal(err)
	}
	st := d.want("back on a", timer.Work, "a")
	if left, _ := st.Left(d.Now()); !st.Running() || !about(left.Milliseconds(), 15*60_000) {
		t.Errorf("restored: %+v", st)
	}
	task, started, ended := d.entry(1)
	if task != "b" || ended != st.Run.Since || !about(ended-started, 3*60_000) || len(srv.Entries()) != 3 {
		t.Errorf("the entry of %s: %d ms", task, ended-started)
	}

	// Paused, it comes back paused.
	d.must(d.Toggle(ctx, d.rev()))
	replaced = d.start("b")
	if err := d.Restore(ctx, replaced); err != nil {
		t.Fatal(err)
	}
	if _, _, ended := d.entry(0); d.want("paused", timer.Work, "a").Running() || ended == 0 {
		t.Error("something still runs")
	}

	// Another device's session isn't ended by an undo here.
	d.must(d.Toggle(ctx, d.rev()))
	replaced = d.start("b")
	other := install(t, srv)
	other.start("c")
	if err := d.Restore(ctx, replaced); !errors.Is(err, ErrMoved) {
		t.Errorf("restore over another device: %v", err)
	}
	d.want("the other's", timer.Work, "c")
	if err := d.Restore(ctx, nil); err != nil {
		t.Error(err)
	}
}

func TestFlowtimeCarriesOn(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.prefs(map[string]any{timer.FieldMode: "flowtime"})
	d.start("a")
	began := d.State().Run.Started
	d.prefs(map[string]any{timer.FieldMode: "pomodoro"}) // later work has another timer
	d.pass(10 * time.Minute)
	replaced := d.start("b")
	st := d.want("carried on", timer.Work, "b")
	if st.Mode != timer.Flowtime || st.Run.Started != began || !about(st.Elapsed(d.Now()).Milliseconds(), 10*60_000) || replaced.TaskID() != "a" {
		t.Errorf("carried on: %+v", st)
	}
	if _, started, ended := d.entry(1); started != began || ended != st.Run.Since || srv.Entries()[0]["taskId"] != "b" {
		t.Errorf("the entry of a: %d to %d", started, ended)
	}
	if focus := srv.Entries()[0]["focus"].(map[string]any); focus["session"] != 0.0 || focus["plannedEndAt"] != nil {
		t.Errorf("a flowtime entry: %v", focus)
	}
	d.must(d.TaskDone(ctx, "b", "c", false))
	if st := d.want("on to c", timer.Work, "c"); st.Run.Started != began {
		t.Errorf("on to c: %+v", st)
	}
	d.must(d.TaskDone(ctx, "c", "", false))
	if st := d.want("no more", timer.Over, "c"); st.Ended.Kind != timer.Completed || !about(st.Ended.Worked.Milliseconds(), 10*60_000) {
		t.Errorf("completed: %+v", st)
	}
}

func TestPausedFlowtimeWaitsOnTheNextTask(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.prefs(map[string]any{timer.FieldMode: "flowtime"})
	d.start("a")
	d.pass(10 * time.Minute)
	d.must(d.Toggle(ctx, d.rev()))
	d.must(d.Next(ctx, d.rev(), "b"))
	if st := d.want("next", timer.Work, "b"); st.Running() || len(srv.Entries()) != 1 {
		t.Errorf("a paused session went on by itself: %+v", st)
	}
	d.must(d.TaskDone(ctx, "b", "c", false))
	if st := d.want("done", timer.Work, "c"); st.Running() || len(srv.Entries()) != 1 {
		t.Errorf("completing its task let it go on: %+v", st)
	}
	d.start("e") // which the user asks for
	if st := d.want("started", timer.Work, "e"); !st.Running() || len(srv.Entries()) != 2 || !about(st.Elapsed(d.Now()).Milliseconds(), 10*60_000) {
		t.Errorf("started: %+v", st)
	}
}

func TestNextLeavesTheRest(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.must(d.Next(ctx, "", "b"))
	if !d.State().None() {
		t.Error("there was no session to move")
	}
	d.start("a")
	d.must(d.Next(ctx, d.rev(), "b"))
	d.want("waiting", timer.Idle, "b")
	if _, _, ended := d.entry(0); ended == 0 {
		t.Error("the entry of a still runs")
	}
	if replaced := d.start("b"); replaced != nil {
		t.Error("nothing was under way")
	}
}

func TestTaskDone(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	d.must(d.TaskDone(offline, "x", "b", true)) // not this session's: no network
	d.pass(5 * time.Minute)
	d.must(d.TaskDone(ctx, "a", "b", false))
	st := d.want("done", timer.Over, "b")
	if e := st.Ended; e.Kind != timer.Completed || e.Task != "a" || e.Elsewhere || shared(t, srv) != st.Session {
		t.Errorf("done: %+v", st)
	}
	if _, _, ended := d.entry(0); ended != st.Ended.At {
		t.Errorf("the entry ends at %d", ended)
	}
	d.must(d.TaskDone(offline, "b", "c", true)) // over by a completion

	d.start("b")
	d.must(d.Stop(ctx, d.rev()))
	d.must(d.TaskDone(offline, "b", "c", false)) // over, and not on the screen
	d.want("still b", timer.Over, "b")
	d.must(d.TaskDone(ctx, "b", "c", true))
	if st := d.want("on to c", timer.Over, "c"); st.Ended.Worked != 0 {
		t.Errorf("on to c: %+v", st)
	}
}

func TestTaskGone(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	d.start("a")
	rev := d.rev()
	if err := d.TaskGone(offline, "x", ""); err != nil {
		t.Errorf("another task: %v", err)
	}
	d.pass(5 * time.Minute)
	if err := d.TaskGone(offline, "a", "b"); err == nil {
		t.Error("the entry's end can't have reached the server")
	}
	st := d.want("gone", timer.Over, "b")
	if !st.Ended.Elsewhere || st.Rev != rev || shared(t, srv).Phase != timer.Work {
		t.Errorf("gone: %+v", st)
	}
	d.pass(time.Minute)
	d.sync()
	if _, _, ended := d.entry(0); ended != st.Ended.At || d.State() != st {
		t.Errorf("the entry ends at %d, want %d", ended, st.Ended.At)
	}
}

func TestHalfReadHistory(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	other := install(t, srv)
	other.prefs(map[string]any{timer.FieldMode: "flowtime"})
	other.start("old")
	other.start("new")
	srv.PageOps = 5

	path := filepath.Join(t.TempDir(), "device.json")
	d := open(t, srv, path)
	pages := 0
	reading, cancel := context.WithCancel(ctx)
	srv.BeforePull = func() {
		if pages++; pages == 4 { // the old session is in, and the new one isn't
			cancel()
		}
	}
	if err := d.Sync(reading); err == nil {
		t.Fatal("the read wasn't cut short")
	}
	srv.BeforePull = nil
	for _, d := range []*device{d, open(t, srv, path)} { // now, and the next time otclip runs
		if d.Known() || !d.Reading() || !d.State().None() || d.Prefs().Mode != timer.Pomodoro {
			t.Errorf("half read: known %v, reading %v, %+v", d.Known(), d.Reading(), d.State())
		}
	}
	d = open(t, srv, path)
	d.sync()
	if !d.Known() || d.Reading() || d.Prefs().Mode != timer.Flowtime || d.State().Session != other.State().Session {
		t.Errorf("read: %+v", d.State())
	}

	// The file has it all now, without the network, and says whose it is.
	if again := open(t, srv, path); again.State() != d.State() || !again.Known() {
		t.Errorf("reopened: %+v", again.State())
	}
	if !open(t, srv, other.path).State().Here {
		t.Error("the other device forgot that it wrote the session")
	}
}

func TestAnswersWhileTheServerTakesItsTime(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	install(t, srv).start("a")
	d := open(t, srv, filepath.Join(t.TempDir(), "device.json"))
	atGate, gate := make(chan bool), make(chan bool)
	srv.BeforePull = func() { atGate <- true; <-gate }

	for _, known := range []bool{false, true} {
		done := make(chan error)
		go func() { done <- d.Sync(ctx) }()
		<-atGate
		answered := make(chan bool)
		go func() {
			defer close(answered)
			if d.Known() != known || d.State().None() == known || d.Reading() == known || d.Prefs().WorkMinutes != 25 || d.Now() == 0 {
				t.Errorf("known %v, reading %v, %+v", d.Known(), d.Reading(), d.State())
			}
			d.CountdownMinutes()
			d.Progress()
			if _, err := d.TaskDone(ctx, "x", "", true); err != nil {
				t.Error(err)
			}
			if err := d.Tick(ctx); err != nil { // nothing is over
				t.Error(err)
			}
		}()
		select {
		case <-answered:
		case <-time.After(5 * time.Second):
			t.Fatal("the screen waits for the server")
		}
		gate <- true
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestCountdown(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	d := install(t, srv)
	if d.CountdownMinutes() != 25 {
		t.Errorf("offered %d before the first", d.CountdownMinutes())
	}
	d.prefs(map[string]any{timer.FieldMode: "countdown"})
	for _, c := range []struct{ given, want int }{{0, 25}, {40, 40}, {0, 40}, {500, 180}} {
		if _, note, err := d.Start(ctx, d.rev(), "a", c.given); err != nil || note != "" {
			t.Fatal(note, err)
		}
		if got := d.State().Run.Length; got != time.Duration(c.want)*time.Minute {
			t.Errorf("given %d: lasts %v", c.given, got)
		}
		d.must(d.Stop(ctx, d.rev()))
	}
	if again := open(t, srv, d.path); again.CountdownMinutes() != 180 {
		t.Errorf("remembered %d", again.CountdownMinutes())
	}
}

func TestPrefs(t *testing.T) {
	srv := serve(t, fakeserver.Options{})
	one, two := install(t, srv), install(t, srv)
	one.prefs(map[string]any{timer.FieldWork: 50, timer.FieldPresets: "15,30"})
	two.sync()
	for _, d := range []*device{one, two} {
		if set := d.Prefs(); set.WorkMinutes != 50 || !slices.Equal(set.Presets, []int{15, 30}) {
			t.Errorf("settings %+v", set)
		}
	}
	one.Prefs().Presets[0] = 99
	if one.Prefs().Presets[0] != 15 {
		t.Error("the settings handed out aren't a copy")
	}
	if err := one.SetPrefs(offline, map[string]any{timer.FieldWork: 30}); err == nil || one.Prefs().WorkMinutes != 50 {
		t.Errorf("without a connection: %v", err)
	}
}

func TestToday(t *testing.T) {
	// Noon, so that no entry of the test falls on another day.
	srv := serve(t, fakeserver.Options{})
	now := time.Now()
	srv.ClockAhead = time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, time.Local).Sub(now)
	d := install(t, srv)
	entry := func(id, user, mode string, started, ended int64) {
		for field, v := range map[string]any{"user_id": user, "focus_mode": mode, "started_at": started, "ended_at": ended} {
			srv.WriteAs("phone", entryEntity, id, field, v, 1000)
		}
	}
	const hour = 3_600_000
	at := d.Now()
	entry("mine", "u1", "flowtime", at-3*hour, at-2*hour)
	entry("yesterday", "u1", "flowtime", at-13*hour, at-11*hour)
	entry("another's", "u2", "flowtime", at-3*hour, at-2*hour)
	entry("plain", "u1", "", at-3*hour, at-2*hour)

	w, err := d.Today(ctx)
	if err != nil || w != (Worked{Done: time.Hour}) || w.Total(at) != time.Hour {
		t.Errorf("today %+v, %v", w, err)
	}
	d.start("a")
	since := d.State().Run.Since
	if w, err = d.Today(ctx); err != nil || w.RunningSince != since || w.Total(since+60_000) != time.Hour+time.Minute {
		t.Errorf("while it runs %+v, %v", w, err)
	}
}

func TestModeName(t *testing.T) {
	for mode, want := range map[timer.Mode]string{timer.Pomodoro: "Pomodoro", timer.Flowtime: "Flowtime", timer.Countdown: "Countdown", "": ""} {
		if got := ModeName(mode); got != want {
			t.Errorf("%q is called %q", mode, got)
		}
	}
}
