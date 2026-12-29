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
//	  - ~deep ~medium ~low the energy the task asks for, or any start of it (~d)
//	  - +30 +30m +2h +1h30 45min 2h   an estimate (+3d and +2w are dates)
//	  - every …           a recurrence rule, to the end of the line (the server validates it)
//	  - every 1/1, every jan 1   every year on that date, the next one first
//	  - "quoted words"    kept in the title as typed, without the quotes
//	  - trailing date and time: today, tomorrow, mon…sun, +3d, +2w, 12-24,
//	    2026-12-24, 4pm, 4:30pm, 16:00, optionally after "at" or "on"
//	  - by <date>, deadline <date>   the deadline, after the date if there is one
//	  - tonight, this evening        This Evening, today unless a date is typed
package quickadd

import (
	"fmt"
	"math"
	"regexp"
	"sort"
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
	var yearly string // the first date of "every 1/1"

	for i := 0; i < len(words); i++ {
		w := words[i]
		lw := strings.ToLower(w)
		switch {
		case strings.HasPrefix(w, quoted):
			keep = append(keep, w)
		case lw == "every" && i+1 < len(words):
			rule := strings.ReplaceAll(strings.Join(words[i:], " "), quoted, "")
			if d, n := yearlyDate(words[i+1:], now); n > 0 {
				yearly = d
				rule = strings.TrimSpace("every year " + strings.ReplaceAll(strings.Join(words[i+1+n:], " "), quoted, ""))
			}
			r.Fields.Recurrence = &rule
			r.Chips = append(r.Chips, chip("recurrence", rule))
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
		case energyOf(w) != "":
			level := energyOf(w)
			r.Fields.Energy = &level
			r.Chips = append(r.Chips, chip("energy", "~"+level))
		case r.Fields.Estimate == nil && durationOf(w) > 0:
			n := durationOf(w)
			r.Fields.Estimate = &n
			r.Chips = append(r.Chips, chip("estimate", trimPunct(w)))
		case r.Fields.ProjectID == nil && len(w) > 1 && w[0] == '#':
			if p, ok := matchProject(w[1:], projects); ok {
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
	// The date of "every 1/1" is the due date: another one stays in the title.
	date, clock := yearly, ""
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

// energyOf reads ~deep, ~medium, ~low or any start of them (~d, ~me, ~L),
// or returns "" (so "~6 people" stays text).
func energyOf(w string) string {
	w = strings.ToLower(trimPunct(w))
	if len(w) < 2 || w[0] != '~' {
		return ""
	}
	for _, level := range []string{"deep", "medium", "low"} {
		if strings.HasPrefix(level, w[1:]) {
			return level
		}
	}
	return ""
}

var (
	durHRe   = regexp.MustCompile(`^(\d+(?:[.,]\d+)?)h(?:(\d{1,2})(?:m|min)?)?$`)
	durMRe   = regexp.MustCompile(`^(\d+)(m|min|mins|minutes)$`)
	durNumRe = regexp.MustCompile(`^\d+$`)
)

// durationOf reads an estimate in minutes as OpenTodo does, or returns 0:
// +30 (minutes), +30m, +45min, +2h, +1h30, +1.5h, and without the plus 45min
// and 2h. +3d and +2w are left to the date.
func durationOf(w string) int {
	t := strings.ToLower(trimPunct(w))
	plus := strings.HasPrefix(t, "+")
	body := strings.TrimPrefix(t, "+")
	minutes := -1.0
	if m := durHRe.FindStringSubmatch(body); m != nil {
		hours, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
		mins := 0.0
		if m[2] != "" {
			v, _ := strconv.Atoi(m[2])
			mins = float64(v)
		}
		if mins > 59 || !plus && m[2] != "" {
			return 0
		}
		minutes = math.Round(hours*60 + mins)
	} else if m := durMRe.FindStringSubmatch(body); m != nil {
		if !plus && m[2] == "m" {
			return 0 // "30m" alone is too easily something else
		}
		v, _ := strconv.Atoi(m[1])
		minutes = float64(v)
	} else if plus && durNumRe.MatchString(body) {
		v, _ := strconv.Atoi(body)
		minutes = float64(v)
	}
	if minutes < 1 || minutes > agenda.MaxEstimate || minutes != math.Trunc(minutes) {
		return 0
	}
	return int(minutes)
}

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

// matchProject finds the project a #token names: an exact name (the
// shallowest when several share it), otherwise the one project whose name
// starts with the token. #Parent/Child names each step exactly.
func matchProject(token string, projects []Name) (Name, bool) {
	byID := make(map[string]Name, len(projects))
	for _, p := range projects {
		byID[p.ID] = p
	}
	if strings.Contains(token, "/") {
		return matchProjectPath(strings.Split(token, "/"), projects, byID)
	}
	want := FoldProject(token)
	if want == "" {
		return Name{}, false
	}
	var exact, prefix []Name
	for _, p := range projects {
		f := FoldProject(p.Name)
		if f == want {
			exact = append(exact, p)
		}
		if strings.HasPrefix(f, want) {
			prefix = append(prefix, p)
		}
	}
	if len(exact) > 0 {
		sort.SliceStable(exact, func(i, j int) bool {
			di, dj := depth(exact[i], byID), depth(exact[j], byID)
			if di != dj {
				return di < dj
			}
			return exact[i].ID < exact[j].ID
		})
		return exact[0], true
	}
	if len(prefix) == 1 {
		return prefix[0], true
	}
	return Name{}, false
}

// matchProjectPath matches #Home/Docs: the last part is the project, and
// each part before it is the parent of the next, all exact names.
func matchProjectPath(parts []string, projects []Name, byID map[string]Name) (Name, bool) {
	for i := range parts {
		parts[i] = FoldProject(parts[i])
		if parts[i] == "" {
			return Name{}, false
		}
	}
	var found []Name
	for _, p := range projects {
		cur, ok := p, true
		for i := len(parts) - 1; i >= 0; i-- {
			if !ok || FoldProject(cur.Name) != parts[i] {
				ok = false
				break
			}
			if i > 0 {
				cur, ok = byID[cur.ParentID]
			}
		}
		if ok {
			found = append(found, p)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return Name{}, false
}

// depth is how many parents a project has.
func depth(p Name, byID map[string]Name) int {
	n := 0
	seen := map[string]bool{p.ID: true}
	for p.ParentID != "" {
		parent, ok := byID[p.ParentID]
		if !ok || seen[parent.ID] {
			break
		}
		seen[parent.ID] = true
		p = parent
		n++
	}
	return n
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

// yearlyDate reads the date after "every" in "every 1/1", "every jan 1" or
// "every 1st january": the next such day, and how many words it takes, or 0.
// OpenTodo has no rule for a date. It repeats "every year" from the due date.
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
