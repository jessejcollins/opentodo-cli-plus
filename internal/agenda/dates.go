package agenda

import (
	"fmt"
	"regexp"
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
			// The next time that day comes round, today included: 2-29
			// waits for a leap year rather than becoming March 1st.
			for y := today.Year(); y <= today.Year()+8; y++ {
				next := time.Date(y, d.Month(), d.Day(), 0, 0, 0, 0, today.Location())
				if next.Day() == d.Day() && DaysBetween(today, next) >= 0 {
					return next.Format(time.DateOnly), true
				}
			}
			return "", false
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

var clockRe = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?(am|pm)?$`)

// ParseClock reads a time of day, 4pm, 4:30pm or 16:00, and returns it
// as HH:MM. A bare number is not a time.
func ParseClock(s string) (string, bool) {
	m := clockRe.FindStringSubmatch(strings.ToLower(s))
	if m == nil {
		return "", false
	}
	h, _ := strconv.Atoi(m[1])
	min := 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	ampm := m[3]
	if ampm == "" && m[2] == "" {
		return "", false // a bare number is not a time
	}
	if ampm != "" && (h < 1 || h > 12) {
		return "", false
	}
	switch ampm {
	case "am":
		if h == 12 {
			h = 0
		}
	case "pm":
		if h < 12 {
			h += 12
		}
	}
	if h > 23 || min > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, min), true
}

// When is what a move expression asks for: a day, a time of day, or both.
type When struct {
	Date   string // YYYY-MM-DD, or "" to keep the day
	Time   string // HH:MM, or "" to keep the time
	NoTime bool   // drop the time of day: "no time", "all day"
	// Rest is a day ParseWhen couldn't read, left for the server's parser
	// ("next week"). The time, if any, is already taken out of it.
	Rest string
}

// ParseWhen reads what is typed to move a task: a day as ParseDate reads it,
// a time of day, or both in either order, with an optional "at" or "on":
//
//	tomorrow 12pm    fri at 9:30    noon tomorrow    16:00    4 pm
//	tomorrow noon    +3 midnight    tomorrow no time    all day
//
// It returns false when nothing is asked for.
func ParseWhen(s string, today time.Time) (When, bool) {
	var w When
	var day []string
	words := strings.Fields(strings.ToLower(s))
	for i := 0; i < len(words); i++ {
		word, next := words[i], ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch {
		case word == "at" || word == "on" || word == "@":
			continue
		case word == "no" && next == "time", word == "all" && next == "day", word == "any" && next == "time":
			w.NoTime = true
			i++
			continue
		case word == "anytime" || word == "allday":
			w.NoTime = true
			continue
		}
		if w.Time == "" {
			clock, used := "", 0
			switch {
			case word == "noon" || word == "midday":
				clock, used = "12:00", 1
			case word == "midnight":
				clock, used = "00:00", 1
			case next == "am" || next == "pm": // "4 pm"
				if c, ok := ParseClock(word + next); ok {
					clock, used = c, 2
				}
			}
			if used == 0 {
				if c, ok := ParseClock(word); ok {
					clock, used = c, 1
				}
			}
			if used > 0 {
				w.Time = clock
				i += used - 1
				continue
			}
		}
		day = append(day, word)
	}
	if w.Time != "" {
		w.NoTime = false
	}
	if len(day) > 0 {
		if d, ok := ParseDate(strings.Join(day, " "), today); ok {
			w.Date = d
		} else {
			w.Rest = strings.Join(day, " ")
		}
	}
	return w, w.Date != "" || w.Time != "" || w.NoTime || w.Rest != ""
}
