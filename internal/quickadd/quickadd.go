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
//	  - every …           a recurrence rule, to the end of the line (the server validates it)
//	  - trailing date and time: today, tomorrow, mon…sun, +3d, +2w, 12-24,
//	    2026-12-24, 4pm, 4:30pm, 16:00, optionally after "at" or "on"
package quickadd

import (
	"fmt"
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

var (
	prioRe = regexp.MustCompile(`^(?i)p([1-4])$`)
	timeRe = regexp.MustCompile(`^(?i)(\d{1,2})(?::(\d{2}))?(am|pm)?$`)
)

// Parse reads line at now, matching #project and @label against the given names.
func Parse(line string, now time.Time, projects, labels []Name) Result {
	var r Result
	words := strings.Fields(line)
	keep := make([]string, 0, len(words))

	for i := 0; i < len(words); i++ {
		w := words[i]
		lw := strings.ToLower(w)
		switch {
		case lw == "every" && i+1 < len(words):
			rule := strings.Join(words[i:], " ")
			r.Fields.Recurrence = &rule
			r.Chips = append(r.Chips, chip("recurrence", rule))
			i = len(words)
		case prioRe.MatchString(w):
			p, _ := strconv.Atoi(w[1:])
			r.Fields.Priority = &p
			r.Chips = append(r.Chips, chip("priority", strings.ToUpper(w)))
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

	// Trailing date and time, in either order, with optional "at"/"on".
	var date, clock string
	for len(keep) > 1 {
		last := keep[len(keep)-1]
		if clock == "" {
			if c, ok := parseClock(last); ok {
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
	if clock != "" && date == "" {
		date = now.Format(time.DateOnly)
		if clock < now.Format("15:04") {
			date = now.AddDate(0, 0, 1).Format(time.DateOnly)
		}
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

func norm(s string) string {
	return strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(s))
}

func match(token string, names []Name) (id, name string, ok bool) {
	t := norm(token)
	for _, n := range names {
		if norm(n.Name) == t {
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

func parseClock(s string) (string, bool) {
	m := timeRe.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	h, _ := strconv.Atoi(m[1])
	min := 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	ampm := strings.ToLower(m[3])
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
