package timer

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	for d, want := range map[time.Duration]string{
		24*time.Minute + 59*time.Second + 999*time.Millisecond: "24:59",
		5 * time.Second:                 "0:05",
		time.Hour + 5*time.Minute:       "1:05:00",
		100*time.Hour + time.Second:     "100:00:01",
		59*time.Minute + 59*time.Second: "59:59",
		0:                               "0:00",
		-3 * time.Second:                "0:00",
	} {
		if got := Clock(d); got != want {
			t.Errorf("Clock(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestNextTask(t *testing.T) {
	focus := []string{"a", "b", "c"}
	for _, c := range []struct{ current, done, want string }{
		{"a", "", "b"}, {"c", "", "a"}, {"b", "c", "a"}, {"a", "bc", ""}, {"x", "", "a"}, {"x", "a", "b"}, {"", "abc", ""},
	} {
		got := NextTask(focus, c.current, func(id string) bool { return !strings.Contains(c.done, id) })
		if got != c.want {
			t.Errorf("after %q with %q done: %q, want %q", c.current, c.done, got, c.want)
		}
	}
	if got := NextTask([]string{"a"}, "a", func(string) bool { return true }); got != "" {
		t.Errorf("the only task is followed by %q", got)
	}
}

func parse(values map[string]string) Settings {
	return ParseSettings(func(f string) json.RawMessage { return json.RawMessage(values[f]) })
}

func TestSettings(t *testing.T) {
	want := Settings{Mode: Pomodoro, WorkMinutes: 25, ShortMinutes: 5, LongMinutes: 15, LongEvery: 4, FlowRatio: 5, Presets: []int{10, 20, 40}}
	if got := DefaultSettings(); !reflect.DeepEqual(got, want) {
		t.Errorf("defaults %+v", got)
	}
	got := parse(map[string]string{FieldMode: `"countdown"`, FieldWork: `180`, FieldShortBreak: `1`, FieldLongBreak: `30.0`, FieldLongEvery: `12`,
		FieldFlowRatio: `6`, FieldAutoStart: `"both"`, FieldSound: `"on"`, FieldAlert: `"long"`, FieldPresets: `"15, 30"`})
	want = Settings{Mode: Countdown, WorkMinutes: 180, ShortMinutes: 1, LongMinutes: 30, LongEvery: 12, FlowRatio: 6,
		AutoBreaks: true, AutoWork: true, Sound: true, LongAlert: true, Presets: []int{15, 30}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v", got)
	}
	for _, bad := range []string{`null`, `"250"`, `0`, `181`, `25.5`, `-1`, `1e99`, `[25]`, `true`, `x`} {
		values := map[string]string{}
		for _, f := range Fields() {
			values[f] = bad
		}
		if got := parse(values); !reflect.DeepEqual(got, DefaultSettings()) {
			t.Errorf("%s reads as %+v", bad, got)
		}
	}
	for text, want := range map[string][]int{
		`"10,10,4,181,x,,60"`: {10, 60}, `"5,180,25,30,35"`: {5, 180, 25, 30}, `"4"`: {10, 20, 40}, `""`: {10, 20, 40},
	} {
		if got := parse(map[string]string{FieldPresets: text}).Presets; !slices.Equal(got, want) {
			t.Errorf("presets %s: %v, want %v", text, got, want)
		}
	}
}

func TestAutoStartRoundTrip(t *testing.T) {
	for _, breaks := range []bool{false, true} {
		for _, work := range []bool{false, true} {
			set := parse(map[string]string{FieldAutoStart: `"` + AutoStart(breaks, work) + `"`})
			if set.AutoBreaks != breaks || set.AutoWork != work {
				t.Errorf("%v, %v became %v, %v", breaks, work, set.AutoBreaks, set.AutoWork)
			}
		}
	}
	if least, most := Limits(FieldLongEvery); least != 1 || most != 12 {
		t.Errorf("limits %d to %d", least, most)
	}
}

const running = `{"v":1,"rev":"r","taskId":"a","mode":"pomodoro","phase":"work","startedAt":1000,"resumedAt":5000,"accumulatedMs":2000,` +
	`"plannedMs":1500000,"cycle":2,"breakKind":null,"entryId":"e","ended":null}`

const over = `{"v":1,"rev":"r","taskId":"b","mode":"flowtime","phase":"done","startedAt":1000,"resumedAt":null,"accumulatedMs":2000,` +
	`"plannedMs":null,"cycle":1,"breakKind":null,"entryId":null,` +
	`"ended":{"kind":"complete","workedMs":2000,"at":3000,"runStartedAt":1000,"taskId":"a","elsewhere":true}}`

func TestRecordFormat(t *testing.T) {
	for text, s := range map[string]Session{
		running: {Rev: "r", Task: "a", Mode: Pomodoro, Phase: Work, Number: 2, Entry: "e",
			Run: Run{Started: 1000, Since: 5000, Counted: 2 * time.Second, Length: 25 * time.Minute}},
		over: {Rev: "r", Task: "b", Mode: Flowtime, Phase: Over, Number: 1, Run: Run{Started: 1000, Counted: 2 * time.Second},
			Ended: Ended{Kind: Completed, Worked: 2 * time.Second, At: 3000, RunStarted: 1000, Task: "a", Elsewhere: true}},
	} {
		if got := s.Record(); got != text {
			t.Errorf("wrote %s\nwant  %s", got, text)
		}
		got, err := ParseRecord(text)
		if err != nil {
			t.Error(err)
		}
		same(t, "read", got, s)
	}
}

func TestRecordKeepsEverySession(t *testing.T) {
	// Whatever the rules lead to is read back as it was written, but for the
	// note that the devices don't share.
	rnd := rand.New(rand.NewPCG(1, 2))
	s, now := Session{}, t0
	for range 3000 {
		set := settings(mode([]Mode{Pomodoro, Flowtime, Countdown}[rnd.IntN(3)]))
		set.AutoBreaks, set.AutoWork = rnd.IntN(2) == 0, rnd.IntN(2) == 0
		now += rnd.Int64N(15 * minute)
		s = settled(s, now, set)
		switch rnd.IntN(9) {
		case 0:
			s = s.Start(now, "a", set, 30)
			s.Entry = "e"
		case 1:
			s = s.Pause(now)
		case 2:
			s = s.Resume(now)
		case 3:
			s = s.Stop(now)
		case 4:
			s = s.TakeBreak(now, set)
		case 5:
			s = s.EndBreak(now)
		case 6:
			s = s.Complete(now, "b", rnd.IntN(2) == 0)
		case 7:
			s = s.Extend(now, 5)
		case 8:
			s = s.Move(now, "c")
		}
		if s.None() {
			continue
		}
		s.Rev = "r"
		got, err := ParseRecord(s.Record())
		if err != nil {
			t.Fatalf("%v: %s", err, s.Record())
		}
		same(t, "read back", got, s)
	}
}

func TestRecordIsReadStrictly(t *testing.T) {
	change := func(text, from, to string) string {
		if !strings.Contains(text, from) {
			t.Fatalf("%s isn't in the record", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	for _, bad := range []string{
		``, `null`, `[]`, `"x"`, `{}`, running + `}`,
		change(running, `"v":1`, `"v":2`), change(running, `"v":1,`, ``),
		change(running, `"rev":"r"`, `"rev":""`), change(running, `"rev":"r"`, `"rev":null`),
		change(running, `"taskId"`, `"TaskId"`), change(running, `"taskId":"a"`, `"taskId":7`),
		change(running, `"pomodoro"`, `"sprint"`), change(running, `"work"`, `"nap"`), change(running, `"work"`, `""`),
		change(running, `"startedAt":1000`, `"startedAt":"1000"`), change(running, `"startedAt":1000`, `"startedAt":null`),
		change(running, `"accumulatedMs":2000`, `"accumulatedMs":9007199254740994`),
		change(running, `"resumedAt":5000,`, ``), change(running, `"plannedMs":1500000`, `"plannedMs":null`),
		change(running, `"cycle":2`, `"cycle":null`), change(running, `"breakKind":null`, `"breakKind":"nap"`),
		change(running, `"breakKind":null,`, ``), change(running, `"entryId":"e"`, `"entryId":5`),
		change(running, `,"ended":null`, ``), change(running, `"work"`, `"break"`),
		change(over, `"complete"`, `"nap"`), change(over, `"at":3000,`, ``), change(over, `"workedMs":2000`, `"workedMs":"2"`),
		change(over, `"elsewhere":true`, `"elsewhere":"yes"`), change(over, `"taskId":"a"`, `"taskId":3`),
		change(over, `"elsewhere":true`, `"nextBreak":4`),
	} {
		if s, err := ParseRecord(bad); err == nil || !s.None() {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, good := range []string{
		change(running, `"v":1`, `"new":{"x":1},"v":1.0`),
		change(running, `"startedAt":1000`, `"startedAt":999.5`),
		change(over, `"elsewhere":true`, `"elsewhere":false,"nextBreak":"nap","new":1`),
	} {
		s, err := ParseRecord(good)
		if err != nil || s.Run.Started != 1000 || s.Ended.NextBreak != "" {
			t.Errorf("%s reads as %+v, %v", good, s, err)
		}
	}
}

func TestAbsurdRecordsDoNotOverflow(t *testing.T) {
	const most = `9007199254740992`
	text := strings.NewReplacer(`1000,`, `-`+most+`,`, `5000,`, `-`+most+`,`, `2000,`, most+`,`, `1500000`, most).Replace(running)
	s, err := ParseRecord(text)
	if err != nil {
		t.Fatal(err)
	}
	if left, ok := s.Left(t0); !ok || left != 0 || s.Elapsed(t0) < 0 || !s.Due(t0) {
		t.Errorf("left %v after %v", left, s.Elapsed(t0))
	}
}
