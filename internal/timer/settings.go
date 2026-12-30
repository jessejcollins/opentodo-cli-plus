package timer

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The fields of the user's preferences that belong to the focus timer.
const (
	FieldRun        = "focus_run" // the session itself, as Record writes it
	FieldMode       = "focus_mode"
	FieldWork       = "focus_work_minutes"
	FieldShortBreak = "focus_short_break_minutes"
	FieldLongBreak  = "focus_long_break_minutes"
	FieldLongEvery  = "focus_long_break_every"
	FieldFlowRatio  = "focus_flow_ratio"
	FieldAutoStart  = "focus_auto_start"
	FieldSound      = "focus_sound"
	FieldAlert      = "focus_alert"
	FieldPresets    = "focus_presets"
)

// How long a countdown can last, in minutes, and what is offered before the
// first one.
const (
	CountdownLeast   = 5
	CountdownMost    = 180
	CountdownDefault = 25
)

// maxPresets is how many countdown lengths are offered.
const maxPresets = 4

// Settings are the user's preferences for the timer.
type Settings struct {
	Mode         Mode // the timer that the next work uses
	WorkMinutes  int
	ShortMinutes int
	LongMinutes  int
	LongEvery    int // the number in the cycle that a long break follows
	FlowRatio    int // minutes of flowtime work for a minute of break
	AutoBreaks   bool
	AutoWork     bool
	Sound        bool
	LongAlert    bool
	Presets      []int // countdown lengths to offer, in minutes
}

// numbers are the least, the most and the default of each number setting.
var numbers = map[string]struct{ least, most, normal int }{
	FieldWork:       {1, 180, 25},
	FieldShortBreak: {1, 180, 5},
	FieldLongBreak:  {1, 180, 15},
	FieldLongEvery:  {1, 12, 4},
	FieldFlowRatio:  {1, 6, 5},
}

// Fields are the names of all the timer's preferences, the session included.
func Fields() []string {
	return []string{FieldRun, FieldMode, FieldWork, FieldShortBreak, FieldLongBreak, FieldLongEvery,
		FieldFlowRatio, FieldAutoStart, FieldSound, FieldAlert, FieldPresets}
}

// Limits are the least and the most that a number setting can be, and 0, 0 for
// any other field.
func Limits(field string) (least, most int) {
	n := numbers[field]
	return n.least, n.most
}

// AutoStart is the value of FieldAutoStart for what is to start by itself.
func AutoStart(breaks, work bool) string {
	switch {
	case breaks && work:
		return "both"
	case breaks:
		return "breaks"
	case work:
		return "work"
	}
	return "none"
}

// DefaultSettings are the settings of an account that never changed any.
func DefaultSettings() Settings {
	return ParseSettings(func(string) json.RawMessage { return nil })
}

// ParseSettings reads the settings from the JSON values of their fields. What
// is missing or makes no sense is the default.
func ParseSettings(value func(field string) json.RawMessage) Settings {
	text := func(field string) string {
		var v string
		_ = json.Unmarshal(value(field), &v)
		return v
	}
	number := func(field string) int {
		n := numbers[field]
		var v float64
		if json.Unmarshal(value(field), &v) != nil || v != math.Trunc(v) || v < float64(n.least) || v > float64(n.most) {
			return n.normal
		}
		return int(v)
	}
	set := Settings{
		Mode:         Mode(text(FieldMode)),
		WorkMinutes:  number(FieldWork),
		ShortMinutes: number(FieldShortBreak),
		LongMinutes:  number(FieldLongBreak),
		LongEvery:    number(FieldLongEvery),
		FlowRatio:    number(FieldFlowRatio),
		Sound:        text(FieldSound) == "on",
		LongAlert:    text(FieldAlert) == "long",
		Presets:      parsePresets(text(FieldPresets)),
	}
	if !set.Mode.known() {
		set.Mode = Pomodoro
	}
	auto := text(FieldAutoStart)
	set.AutoBreaks = auto == "breaks" || auto == "both"
	set.AutoWork = auto == "work" || auto == "both"
	return set
}

// parsePresets reads countdown lengths such as "10,20,40".
func parsePresets(text string) []int {
	var out []int
	for part := range strings.SplitSeq(text, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < CountdownLeast || n > CountdownMost || slices.Contains(out, n) {
			continue
		}
		if out = append(out, n); len(out) == maxPresets {
			break
		}
	}
	if out == nil {
		return []int{10, 20, 40}
	}
	return out
}

// breakLength is how long a break lasts. The one of flowtime depends on the
// time worked before it.
func (set Settings) breakLength(mode Mode, kind BreakKind, worked time.Duration) time.Duration {
	switch {
	case mode == Flowtime:
		return max(time.Minute, (worked / time.Duration(set.FlowRatio)).Round(time.Minute))
	case kind == Long:
		return minutes(set.LongMinutes)
	}
	return minutes(set.ShortMinutes)
}

func (m Mode) known() bool { return m == Pomodoro || m == Flowtime || m == Countdown }
