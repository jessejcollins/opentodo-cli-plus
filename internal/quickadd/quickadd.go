// Package quickadd is a small, local quick-add parser. otclip uses it for
// accounts with end-to-end encryption, where sending the typed line to the
// server's parser would reveal it, and as a fallback when the server parser
// is unavailable. It understands a useful subset of OpenTodo's grammar:
//
//		Call mom tomorrow 4pm p1 #Family @phone every week
//
//	  - p1..p4            priority
//	  - #project          an existing project: case-insensitive, spaces, - and _
//	                      ignored, an exact name or else a unique prefix;
//	                      #Parent/Child names a sub-project
//	  - @label            a label (created when it does not exist)
//	  - ~deep ~medium ~low ~minimal  the energy the task asks for, or any start
//	    of it (~d)
//	  - +30 +30m +2h +1h30 45min 2h   an estimate (+3d and +2w are dates)
//	  - every …           a repeat rule. A time right after it is the due time, and
//	                      without a date the task is due on the rule's first one.
//	                      One that isn't in OpenTodo's grammar runs to the end of
//	                      the line, and the server says what is wrong with it
//	  - every 1/1, every jan 1   every year on that date, the next one first
//	  - "quoted words"    kept in the title as typed, without the quotes
//	  - trailing date and time: today, tomorrow, mon…sun, +3d, +2w, 12-24,
//	    2026-12-24, 4pm, 4:30pm, 16:00, optionally after "at" or "on"
//	  - by <date>, deadline <date>   the deadline, after the date if there is one
//	  - tonight, this evening        This Evening, today unless a date is typed
package quickadd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Name is a project or label the parser can match. ParentID is the project a
// sub-project belongs to, for #Parent/Child.
type Name struct {
	ID       string
	Name     string
	ParentID string
}

// Result is a parsed line.
type Result struct {
	Title  string
	Fields api.QuickAddFields
	Chips  []api.QuickAddChip // for the preview; Start/End are not set
	// RuleDate is true when no date was typed, and Fields.Due has the first
	// one of the repeat rule.
	RuleDate bool
}

var prioRe = regexp.MustCompile(`^(?i)p([1-4])$`)

// quoted marks a word typed inside double quotes: it matches nothing and
// stays in the title as typed.
const quoted = "\x00"

// Parse reads line at now, matching #project and @label against the given names.
// As in OpenTodo, the first priority, project or estimate counts and a second
// one stays in the title; the last energy counts.
func Parse(line string, now time.Time, projects, labels []Name) Result {
	var r Result
	words := tokenize(line)
	keep := make([]string, 0, len(words))
	evening := false
	ruleAt, rule, ruleLen := findRule(words, now)
	var date, clock, deadline string

	// closeLine takes the date, the time and the deadline from the end of the
	// words kept so far. It runs at the end of the line and at its repeat rule,
	// as "every" ends a line's words too: "Pay rent fri 5pm every month p1".
	closeLine := func() {
		// "by" or "deadline" and a date. A deadline has no time, so "by fri
		// 5pm" is left to be read as a due date below.
		if len(keep) > 2 && deadline == "" {
			if d, n, ok := parseTrailingDate(keep, now); ok && len(keep) > n+1 {
				if w := strings.ToLower(keep[len(keep)-n-1]); w == "by" || w == "deadline" {
					deadline, keep = d, keep[:len(keep)-n-1]
				}
			}
		}
		// The date and the time, in either order, with optional "at"/"on".
		// The date of "every 1/1" is the due date: another one stays in the
		// title.
		timed := false
		for len(keep) > 1 {
			if clock == "" {
				if c, ok := agenda.ParseClock(keep[len(keep)-1]); ok {
					clock, timed = c, true
					keep = trimFiller(keep[:len(keep)-1], "at")
					continue
				}
			}
			if date == "" && !rule.yearly {
				if d, n, ok := parseTrailingDate(keep, now); ok {
					date = d
					keep = trimFiller(keep[:len(keep)-n], "on")
					continue
				}
			}
			break
		}
		if timed {
			// "Call back by 5pm" is due at 17:00.
			keep = trimFiller(keep, "by")
		}
	}

	for i := 0; i < len(words); i++ {
		w := words[i]
		lw := strings.ToLower(w)
		energy, estimate := parseEnergy(w), parseEstimate(w)
		switch {
		case strings.HasPrefix(w, quoted):
			keep = append(keep, w)
		case i == ruleAt:
			closeLine()
			i += ruleLen - 1
			// "every wednesday 8am", "every wednesday at 8am"
			next := i + 1
			if next+1 < len(words) && strings.EqualFold(words[next], "at") {
				next++
			}
			if clock == "" && next < len(words) {
				if c, ok := agenda.ParseClock(trimPunct(words[next])); ok {
					clock, i = c, next
				}
			}
			r.Fields.Recurrence = &rule.text
			r.Chips = append(r.Chips, chip("recurrence", rule.text))
		case lw == "every" && ruleAt < 0 && i+1 < len(words):
			text := strings.ReplaceAll(strings.Join(words[i:], " "), quoted, "")
			r.Fields.Recurrence = &text
			r.Chips = append(r.Chips, chip("recurrence", text))
			i = len(words)
		case lw == "tonight" || lw == "this" && i+1 < len(words) && strings.ToLower(words[i+1]) == "evening":
			if lw == "this" {
				i++
			}
			evening = true
			r.Chips = append(r.Chips, chip("evening", "This Evening"))
		case r.Fields.Priority == nil && prioRe.MatchString(trimPunct(w)):
			p, _ := strconv.Atoi(trimPunct(w)[1:])
			r.Fields.Priority = &p
			r.Chips = append(r.Chips, chip("priority", fmt.Sprintf("P%d", p)))
		case energy != "":
			r.Fields.Energy = &energy
			r.Chips = append(r.Chips, chip("energy", "~"+energy))
		case r.Fields.Estimate == nil && estimate > 0:
			r.Fields.Estimate = &estimate
			r.Chips = append(r.Chips, chip("estimate", trimPunct(w)))
		case r.Fields.ProjectID == nil && len(w) > 1 && w[0] == '#':
			if p, ok := findProject(w[1:], projects); ok {
				r.Fields.ProjectID = &p.ID
				r.Chips = append(r.Chips, chip("project", "#"+p.Name))
			} else {
				keep = append(keep, w)
			}
		case len(trimPunct(w)) > 1 && w[0] == '@':
			token := trimPunct(w)[1:]
			id, name, ok := match(token, labels)
			if !ok {
				name = token
			}
			r.Fields.Labels = append(r.Fields.Labels, api.QuickAddLabel{ID: id, Name: name})
			r.Chips = append(r.Chips, chip("label", "@"+name))
		default:
			keep = append(keep, w)
		}
	}

	closeLine()
	// The rule's first date: today counts, unless its time has passed.
	first := func() string {
		if clock != "" && clock < now.Format("15:04") {
			return rule.first(now.AddDate(0, 0, 1))
		}
		return rule.first(now)
	}
	if rule.yearly {
		date = first()
	}
	if evening {
		// This evening is today's, whatever the time.
		if date == "" {
			date = now.Format(time.DateOnly)
		}
		t := true
		r.Fields.Evening = &t
	}
	if ruleAt >= 0 && date == "" {
		date, r.RuleDate = first(), true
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
		r.Chips = append([]api.QuickAddChip{DueChip(*r.Fields.Due, now)}, r.Chips...)
	}
	r.Title = strings.ReplaceAll(strings.Join(keep, " "), quoted, "")
	return r
}

// tokenize splits line into words. A balanced pair of double quotes keeps
// the words between them as typed: each is marked with quoted, and the
// quotes go. An unpaired quote is an ordinary character.
func tokenize(line string) []string {
	var marks []int
	for i, c := range line {
		if c == '"' {
			marks = append(marks, i)
		}
	}
	pair := map[int]bool{}
	for k := 0; k+1 < len(marks); k += 2 {
		pair[marks[k]], pair[marks[k+1]] = true, true
	}
	var words []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if cur.Len() > 0 {
			w := cur.String()
			if inQuote {
				w = quoted + w
			}
			words = append(words, w)
			cur.Reset()
		}
	}
	for i, c := range line {
		switch {
		case pair[i]:
			flush()
			inQuote = !inQuote
		case unicode.IsSpace(c):
			flush()
		default:
			cur.WriteRune(c)
		}
	}
	flush()
	return words
}

// trimPunct drops a comma or semicolon typed after a token ("@call,").
func trimPunct(s string) string { return strings.TrimRight(s, ",;") }

// FoldProject folds a project name as OpenTodo compares them: case, spaces,
// - and _ ignored, so #homegarden and #home-garden both name "Home Garden".
func FoldProject(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) || c == '-' || c == '_' {
			return -1
		}
		return unicode.ToLower(c)
	}, s)
}

// DueChip shows a due date and its time in the preview.
func DueChip(due api.Due, now time.Time) api.QuickAddChip {
	return chip("due", strings.TrimSpace(agenda.DayTitle(due.Date, now)+" "+due.Time))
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

var (
	numericDayRe = regexp.MustCompile(`^\d{1,2}[-/]\d{1,2}$`)
	monthDayRe   = regexp.MustCompile(`^(\d{1,2})(?:st|nd|rd|th)?$`)
)

// findRule finds the line's repeat rule: where it starts, or -1, and how many
// words it takes. An "every" that starts no rule is passed over.
func findRule(words []string, now time.Time) (at int, r repeat, n int) {
	for i, w := range words {
		if !strings.EqualFold(w, "every") {
			continue
		}
		if r, n := readRepeat(words[i:], now); n > 0 {
			return i, r, n
		}
	}
	return -1, repeat{}, 0
}

// yearlyDate reads a date without its year, as in "every 1/1", "every jan 1"
// or "every 1st january": the next such day, and how many words it takes, or 0.
func yearlyDate(words []string, now time.Time) (string, int) {
	first := trimPunct(words[0])
	if numericDayRe.MatchString(first) {
		if d, ok := agenda.ParseDate(first, now); ok {
			return d, 1
		}
		return "", 0
	}
	if len(words) < 2 {
		return "", 0
	}
	second := trimPunct(words[1])
	for _, p := range [][2]string{{first, second}, {second, first}} {
		month, day := monthOf(p[0]), monthDayRe.FindStringSubmatch(strings.ToLower(p[1]))
		if month == 0 || day == nil {
			continue
		}
		if d, ok := agenda.ParseDate(fmt.Sprintf("%d/%s", month, day[1]), now); ok {
			return d, 2
		}
	}
	return "", 0
}

// monthOf reads a month's name, or its first three letters or more, or
// returns 0.
func monthOf(w string) int {
	w = strings.ToLower(strings.TrimSuffix(w, "."))
	if len(w) < 3 {
		return 0
	}
	for m := time.January; m <= time.December; m++ {
		if strings.HasPrefix(strings.ToLower(m.String()), w) {
			return int(m)
		}
	}
	return 0
}

// parseTrailingDate recognizes a date at the end of words and how many words it used.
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
