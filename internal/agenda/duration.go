package agenda

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// MaxEstimate is the longest estimate OpenTodo takes: 7 days, in minutes.
const MaxEstimate = 10080

var (
	durHoursMinutes = regexp.MustCompile(`^(\d+)h(?:(\d+)m?)?$`)
	durMinutes      = regexp.MustCompile(`^(\d+)m?$`)
	durDecimalHours = regexp.MustCompile(`^(\d*[.,]\d+)h$`)
	durClock        = regexp.MustCompile(`^(\d+):([0-5]\d)$`)
)

// ParseDuration reads a length of time as OpenTodo's quick add writes
// estimates: 30, 30m, 45min, 2h, 1h30, 1h30m, 1.5h, and also 1:30 and
// "1h 30m". A leading + is allowed. It returns the minutes, and false for
// anything else or for less than a minute.
func ParseDuration(s string) (int, bool) {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	s = strings.TrimPrefix(s, "+")
	for _, unit := range []struct{ long, short string }{
		{"minutes", "m"}, {"minute", "m"}, {"mins", "m"}, {"min", "m"},
		{"hours", "h"}, {"hour", "h"}, {"hrs", "h"}, {"hr", "h"},
	} {
		s = strings.ReplaceAll(s, unit.long, unit.short)
	}
	var minutes float64
	switch {
	case durMinutes.MatchString(s):
		n, err := strconv.Atoi(durMinutes.FindStringSubmatch(s)[1])
		if err != nil {
			return 0, false
		}
		minutes = float64(n)
	case durHoursMinutes.MatchString(s):
		m := durHoursMinutes.FindStringSubmatch(s)
		h, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, false
		}
		minutes = float64(h) * 60
		if m[2] != "" {
			n, err := strconv.Atoi(m[2])
			if err != nil {
				return 0, false
			}
			minutes += float64(n)
		}
	case durDecimalHours.MatchString(s):
		h, err := strconv.ParseFloat(strings.Replace(durDecimalHours.FindStringSubmatch(s)[1], ",", ".", 1), 64)
		if err != nil {
			return 0, false
		}
		minutes = math.Round(h * 60)
	case durClock.MatchString(s):
		m := durClock.FindStringSubmatch(s)
		h, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, false
		}
		n, _ := strconv.Atoi(m[2])
		minutes = float64(h)*60 + float64(n)
	default:
		return 0, false
	}
	if minutes < 1 || minutes > 1e9 {
		return 0, false
	}
	return int(minutes), true
}
