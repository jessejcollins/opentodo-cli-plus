// Package quickadd is a small, local quick-add parser. otclip uses it for
// accounts with end-to-end encryption, where sending the typed line to the
// server's parser would reveal it, and as a fallback when the server parser
// is unavailable. It understands a useful subset of OpenTodo's grammar:
//
//		Call mom tomorrow 4pm p1 #Family @phone every week
//
//	  - p1..p4            priority
//	  - #project          an existing project (case-insensitive; - and _ match spaces)
//	  - @label            a label (created when it does not exist)
//	  - ~deep ~medium ~low the energy the task asks for
//	  - +30m +2h +1h30    an estimate (with its unit: +3d and +2w are dates)
//	  - every …           a recurrence rule, to the end of the line (the server validates it)
//	  - trailing date and time: today, tomorrow, mon…sun, +3d, +2w, 12-24,
//	    2026-12-24, 4pm, 4:30pm, 16:00, optionally after "at" or "on"
//	  - by <date>, deadline <date>   the deadline, after the date if there is one
//	  - tonight, this evening        This Evening, today unless a date is typed
package quickadd

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Name is a project or label the parser can match.
type Name struct {
	ID   string
	Name string
}

// Result is a parsed line.
type Result struct {
	Title  string
	Fields api.QuickAddFields
	Chips  []api.QuickAddChip // for the preview; Start/End are not set
}

var prioRe = regexp.MustCompile(`^(?i)p([1-4])$`)

// estimateRe is an estimate: + and a length with its unit, such as +30m,
// +45min, +2h, +1h30 or +1.5h. A bare number (+3) is left to the date.
var estimateRe = regexp.MustCompile(`^\+\d*[.,]?\d+(m|min|mins|h|hr|hrs)\d{0,2}m?$`)

// Parse reads line at now, matching #project and @label against the given names.
func Parse(line string, now time.Time, projects, labels []Name) Result {
	var r Result
	words := strings.Fields(line)
	keep := make([]string, 0, len(words))
	evening := false

	for i := 0; i < len(words); i++ {
		w := words[i]
		lw := strings.ToLower(w)
		switch {
		case lw == "every" && i+1 < len(words):
			rule := strings.Join(words[i:], " ")
			r.Fields.Recurrence = &rule
			r.Chips = append(r.Chips, chip("recurrence", rule))
			i = len(words)
		case lw == "tonight" || lw == "this" && i+1 < len(words) && strings.ToLower(words[i+1]) == "evening":
			if lw == "this" {
				i++
			}
			evening = true
			r.Chips = append(r.Chips, chip("evening", "This Evening"))
		case prioRe.MatchString(w):
			p, _ := strconv.Atoi(w[1:])
			r.Fields.Priority = &p
			r.Chips = append(r.Chips, chip("priority", strings.ToUpper(w)))
		case lw == "~deep" || lw == "~medium" || lw == "~low":
			level := lw[1:]
			r.Fields.Energy = &level
			r.Chips = append(r.Chips, chip("energy", lw))
		case estimateRe.MatchString(lw):
			if n, ok := agenda.ParseDuration(lw); ok && n <= agenda.MaxEstimate {
				r.Fields.Estimate = &n
				r.Chips = append(r.Chips, chip("estimate", w))
			} else {
				keep = append(keep, w)
			}
		case len(w) > 1 && w[0] == '#':
			if id, name, ok := match(w[1:], projects); ok {
				r.Fields.ProjectID = &id
				r.Chips = append(r.Chips, chip("project", "#"+name))
			} else {
				keep = append(keep, w)
			}
		case len(w) > 1 && w[0] == '@':
			id, name, ok := match(w[1:], labels)
			if !ok {
				name = w[1:]
			}
			r.Fields.Labels = append(r.Fields.Labels, api.QuickAddLabel{ID: id, Name: name})
			r.Chips = append(r.Chips, chip("label", "@"+name))
		default:
			keep = append(keep, w)
		}
	}

	// A deadline closes the line: "by" or "deadline" and a date. It has no
	// time, so "by fri 5pm" is left to be read as a due date below.
	var deadline string
	if len(keep) > 2 {
		if d, n, ok := parseTrailingDate(keep, now); ok && len(keep) > n+1 {
			if w := strings.ToLower(keep[len(keep)-n-1]); w == "by" || w == "deadline" {
				deadline, keep = d, keep[:len(keep)-n-1]
			}
		}
	}

	// Trailing date and time, in either order, with optional "at"/"on".
	var date, clock string
	for len(keep) > 1 {
		last := keep[len(keep)-1]
		if clock == "" {
			if c, ok := agenda.ParseClock(last); ok {
				clock = c
				keep = trimFiller(keep[:len(keep)-1], "at")
				continue
			}
		}
		if date == "" {
			if d, n, ok := parseTrailingDate(keep, now); ok {
				date = d
				keep = trimFiller(keep[:len(keep)-n], "on")
				continue
			}
		}
		break
	}
	if clock != "" {
		// "Call back by 5pm" is due at 17:00.
		keep = trimFiller(keep, "by")
	}
	if evening {
		// This evening is today's, whatever the time.
		if date == "" {
			date = now.Format(time.DateOnly)
		}
		t := true
		r.Fields.Evening = &t
	}
	if clock != "" && date == "" {
		date = now.Format(time.DateOnly)
		// A deadline of today keeps a time that has passed on today.
		if clock < now.Format("15:04") && deadline != date {
			date = now.AddDate(0, 0, 1).Format(time.DateOnly)
		}
	}
	if deadline != "" {
		r.Fields.Deadline = &deadline
		r.Chips = append([]api.QuickAddChip{chip("deadline", "by "+agenda.DayTitle(deadline, now))}, r.Chips...)
	}
	if date != "" {
		r.Fields.Due = &api.Due{Date: date, Time: clock}
		label := agenda.DayTitle(date, now)
		if clock != "" {
			label += " " + clock
		}
		r.Chips = append([]api.QuickAddChip{chip("due", label)}, r.Chips...)
	}
	r.Title = strings.Join(keep, " ")
	return r
}

func chip(kind, text string) api.QuickAddChip { return api.QuickAddChip{Kind: kind, Text: text} }

func trimFiller(words []string, filler string) []string {
	if n := len(words); n > 1 && strings.EqualFold(words[n-1], filler) {
		return words[:n-1]
	}
	return words
}

func match(token string, names []Name) (id, name string, ok bool) {
	t := agenda.FoldName(token)
	for _, n := range names {
		if agenda.FoldName(n.Name) == t {
			return n.ID, n.Name, true
		}
	}
	return "", "", false
}

var quickWeekdays = map[string]bool{
	"mon": true, "monday": true, "tue": true, "tues": true, "tuesday": true,
	"wed": true, "wednesday": true, "thu": true, "thur": true, "thurs": true, "thursday": true,
	"fri": true, "friday": true, "sat": true, "saturday": true, "sun": true, "sunday": true,
}

// parseTrailingDate recognises a date at the end of words and how many words it used.
func parseTrailingDate(words []string, now time.Time) (string, int, bool) {
	n := len(words)
	last := strings.ToLower(words[n-1])
	if n >= 3 && strings.EqualFold(words[n-2], "next") && quickWeekdays[last] {
		d, ok := agenda.ParseDate(last, now)
		return d, 2, ok
	}
	switch {
	case last == "today" || last == "tomorrow" || last == "tmr" || last == "tod" || last == "tom",
		quickWeekdays[last],
		strings.HasPrefix(last, "+"),
		strings.ContainsAny(last, "-/") && last[0] >= '0' && last[0] <= '9':
		if d, ok := agenda.ParseDate(last, now); ok {
			return d, 1, true
		}
	}
	return "", 0, false
}
