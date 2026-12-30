package timer

import (
	"encoding/json"
	"fmt"
	"math"
)

const (
	recordVersion = 1
	// maxNumber is the largest whole number that every program reading the
	// record can hold exactly.
	maxNumber = 1 << 53
)

// record is a session as the user's devices share it, in FieldRun. OpenTodo's
// apps read and write it too, so its names and types are given.
type record struct {
	V             int          `json:"v"`
	Rev           string       `json:"rev"`
	TaskID        string       `json:"taskId"`
	Mode          Mode         `json:"mode"`
	Phase         Phase        `json:"phase"`
	StartedAt     int64        `json:"startedAt"`
	ResumedAt     *int64       `json:"resumedAt"`
	AccumulatedMs int64        `json:"accumulatedMs"`
	PlannedMs     *int64       `json:"plannedMs"`
	Cycle         int          `json:"cycle"`
	BreakKind     *BreakKind   `json:"breakKind"`
	EntryID       *string      `json:"entryId"`
	Ended         *endedRecord `json:"ended"`
}

type endedRecord struct {
	Kind         EndKind   `json:"kind"`
	WorkedMs     int64     `json:"workedMs"`
	At           int64     `json:"at"`
	RunStartedAt int64     `json:"runStartedAt"`
	NextBreak    BreakKind `json:"nextBreak,omitempty"`
	TaskID       string    `json:"taskId,omitempty"`
	Elsewhere    bool      `json:"elsewhere,omitempty"`
	Auto         bool      `json:"auto,omitempty"`
}

// Record is the session as text for the user's other devices.
func (s Session) Record() string {
	r := record{
		V: recordVersion, Rev: s.Rev, TaskID: s.Task, Mode: s.Mode, Phase: s.Phase,
		StartedAt: s.Run.Started, ResumedAt: orNull(s.Run.Since),
		AccumulatedMs: s.Run.Counted.Milliseconds(), PlannedMs: orNull(s.Run.Length.Milliseconds()),
		Cycle: s.Number, BreakKind: orNull(s.BreakKind), EntryID: orNull(s.Entry),
	}
	if e := s.Ended; e.Kind != "" {
		r.Ended = &endedRecord{Kind: e.Kind, WorkedMs: e.Worked.Milliseconds(), At: e.At, RunStartedAt: e.RunStarted,
			NextBreak: e.NextBreak, TaskID: e.Task, Elsewhere: e.Elsewhere, Auto: e.Auto}
	}
	b, _ := json.Marshal(r) // only text and whole numbers: it can't fail
	return string(b)
}

// ParseRecord reads what Record or another program wrote. It accepts nothing
// that isn't exactly a record: half a session would be worse than none.
func ParseRecord(text string) (Session, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &keys); err != nil {
		return Session{}, fmt.Errorf("focus session: %w", err)
	}
	r := reading{keys: keys}
	if v := r.number("v"); v != recordVersion {
		r.fail("v")
	}
	s := Session{
		Rev:    r.text("rev"),
		Task:   r.text("taskId"),
		Mode:   Mode(r.text("mode")),
		Phase:  Phase(r.text("phase")),
		Number: int(max(1, r.number("cycle"))),
		Run: Run{
			Started: r.number("startedAt"),
			Counted: length(r.number("accumulatedMs")),
		},
	}
	since, planned := r.numberOrNull("resumedAt"), r.numberOrNull("plannedMs")
	kind, entry := BreakKind(r.textOrNull("breakKind")), r.textOrNull("entryId")
	s.Run.Length = length(planned)
	if !r.null("ended") {
		s.Ended = r.ended("ended")
	}

	if s.Rev == "" {
		r.fail("rev")
	}
	if !s.Mode.known() {
		r.fail("mode")
	}
	if kind != "" && !kind.known() {
		r.fail("breakKind")
	}
	switch s.Phase {
	case Idle, Over:
	case Work:
		s.Run.Since, s.Entry = since, entry
		if s.Mode != Flowtime && s.Run.Length == 0 {
			r.fail("plannedMs")
		}
	case Break:
		s.Run.Since, s.BreakKind = since, kind
		if kind == "" {
			r.fail("breakKind")
		}
		if s.Run.Length == 0 {
			r.fail("plannedMs")
		}
	default:
		r.fail("phase")
	}
	if r.bad != "" {
		return Session{}, fmt.Errorf("focus session: %s isn't usable", r.bad)
	}
	return s, nil
}

// reading takes the values of a JSON object by their exact names, and
// remembers the first that is missing or of the wrong type.
type reading struct {
	keys map[string]json.RawMessage
	bad  string
}

func (r *reading) fail(key string) {
	if r.bad == "" {
		r.bad = key
	}
}

// null reports whether key holds null, which is a value and not a missing one.
func (r *reading) null(key string) bool { return string(r.keys[key]) == "null" }

func (r *reading) text(key string) string {
	var v string
	if r.null(key) || json.Unmarshal(r.keys[key], &v) != nil {
		r.fail(key)
	}
	return v
}

func (r *reading) textOrNull(key string) string {
	if r.null(key) {
		return ""
	}
	return r.text(key)
}

func (r *reading) number(key string) int64 {
	var v float64
	if r.null(key) || json.Unmarshal(r.keys[key], &v) != nil || math.Abs(v) > maxNumber {
		r.fail(key)
		return 0
	}
	return int64(math.Round(v))
}

func (r *reading) numberOrNull(key string) int64 {
	if r.null(key) {
		return 0
	}
	return r.number(key)
}

// flag is a value that is left out, or null, unless it is true.
func (r *reading) flag(key string) bool {
	var v bool
	if raw, ok := r.keys[key]; ok && json.Unmarshal(raw, &v) != nil {
		r.fail(key)
	}
	return v
}

// optional is a text that is left out, or null, when there is none.
func (r *reading) optional(key string) string {
	if _, ok := r.keys[key]; !ok {
		return ""
	}
	return r.textOrNull(key)
}

func (r *reading) ended(key string) Ended {
	in := reading{}
	if json.Unmarshal(r.keys[key], &in.keys) != nil {
		r.fail(key)
		return Ended{}
	}
	e := Ended{
		Kind:       EndKind(in.text("kind")),
		Worked:     length(in.number("workedMs")),
		At:         in.number("at"),
		RunStarted: in.number("runStartedAt"),
		NextBreak:  BreakKind(in.optional("nextBreak")),
		Task:       in.optional("taskId"),
		Elsewhere:  in.flag("elsewhere"),
		Auto:       in.flag("auto"),
	}
	if e.Kind != WorkEnded && e.Kind != BreakEnded && e.Kind != Completed {
		in.fail("kind")
	}
	if !e.NextBreak.known() {
		e.NextBreak = "" // a kind from a newer version: the cycle decides
	}
	if in.bad != "" {
		r.fail(key + "." + in.bad)
	}
	return e
}

func (k BreakKind) known() bool { return k == Short || k == Long }

// orNull is a pointer to v, or nil for nothing, which JSON writes as null.
func orNull[T comparable](v T) *T {
	var nothing T
	if v == nothing {
		return nil
	}
	return &v
}
