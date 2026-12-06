package agenda

import (
	"strconv"
	"strings"
	"time"
)

// ParseDate reads a short date expression relative to today and returns a
// YYYY-MM-DD date. It accepts:
//
//	today, tod             tomorrow, tom, tmr
//	+3, 3, +3d, +2w        days or weeks from today
//	mon, tuesday, next fri the next such weekday (never today)
//	2026-12-24, 12-24, 12/24
//
// It returns false for anything else, so a caller can fall back to the
// server's natural-language parser.
func ParseDate(s string, today time.Time) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	day := func(n int) (string, bool) { return today.AddDate(0, 0, n).Format(time.DateOnly), true }
	switch s {
	case "today", "tod", "now":
		return day(0)
	case "tomorrow", "tom", "tm", "tmr":
		return day(1)
	}
	if n, ok := parseOffset(s); ok {
		return day(n)
	}
	if wd, ok := parseWeekday(strings.TrimPrefix(s, "next ")); ok {
		n := (int(wd) - int(today.Weekday()) + 7) % 7
		if n == 0 {
			n = 7
		}
		return day(n)
	}
	for _, layout := range []string{time.DateOnly, "2006/01/02"} {
		if d, err := time.ParseInLocation(layout, s, today.Location()); err == nil {
			return d.Format(time.DateOnly), true
		}
	}
	for _, layout := range []string{"01-02", "1-2", "01/02", "1/2"} {
		if d, err := time.ParseInLocation(layout, s, today.Location()); err == nil {
			d = time.Date(today.Year(), d.Month(), d.Day(), 0, 0, 0, 0, today.Location())
			if DaysBetween(today, d) < 0 {
				d = d.AddDate(1, 0, 0)
			}
			return d.Format(time.DateOnly), true
		}
	}
	return "", false
}

func parseOffset(s string) (int, bool) {
	s = strings.TrimPrefix(s, "+")
	mult := 1
	switch {
	case strings.HasSuffix(s, "d"):
		s = strings.TrimSuffix(s, "d")
	case strings.HasSuffix(s, "w"):
		s, mult = strings.TrimSuffix(s, "w"), 7
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 3660 {
		return 0, false
	}
	return n * mult, true
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func parseWeekday(s string) (time.Weekday, bool) {
	if len(s) < 2 {
		return 0, false
	}
	for i, name := range weekdays {
		if strings.HasPrefix(name, s) {
			// "t" and "s" are ambiguous and excluded by the length check;
			// "tu"/"th" and "sa"/"su" are unique.
			return time.Weekday(i), true
		}
	}
	return 0, false
}
