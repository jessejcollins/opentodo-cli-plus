package quickadd

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

// repeat is a repeat rule, one of the patterns in OpenTodo's documentation
// (docs/recurrence.md).
type repeat struct {
	text string // as OpenTodo writes it: "every 2nd tuesday"
	// on reports whether the rule falls on a day. It is nil for a rule that
	// counts from the due date, such as "every 3 days": any day can be first.
	on func(time.Time) bool
	// yearly is a date typed as the rule: "every 1/1". OpenTodo has no such
	// rule. It repeats "every year" from the due date.
	yearly bool
}

// first is the rule's first date from the day of from on.
func (r repeat) first(from time.Time) string {
	for i := 0; r.on != nil && i <= 8*366; i++ { // to the next leap year but one
		if d := from.AddDate(0, 0, i); r.on(d) {
			return d.Format(time.DateOnly)
		}
	}
	return from.Format(time.DateOnly)
}

// FirstDate is the first date (YYYY-MM-DD) of rule from the day of from on. A
// rule that counts from the due date can start on any day, so it is from's.
func FirstDate(rule string, from time.Time) string {
	r, _ := readRepeat(strings.Fields(rule), from)
	return r.first(from)
}

// readRepeat reads the rule that starts at words[0], "every", and returns it
// with how many words it takes, or 0 when they aren't a rule. What follows the
// rule is left alone: "every wednesday 8am" takes two words.
func readRepeat(words []string, now time.Time) (repeat, int) {
	p := &ruleReader{now: now}
	for i, w := range words {
		if strings.HasPrefix(w, quoted) {
			break
		}
		parts := strings.FieldsFunc(strings.ToLower(w), func(c rune) bool { return c == ',' || c == ';' })
		for k, part := range parts {
			ends := k == len(parts)-1
			p.toks = append(p.toks, ruleToken{part, i + 1, ends, !ends || trimPunct(w) != w})
		}
	}
	if !p.take("every") {
		return repeat{}, 0
	}
	r, interval, ok := p.pattern()
	if !ok {
		return repeat{}, 0
	}
	if interval && p.take("after", "completion") {
		r.text += " after completion"
	}
	if n := p.number(p.i + 1); p.at(0) == "for" && n > 0 && p.at(2) == "times" {
		p.i += 3
		r.text += fmt.Sprintf(" for %d times", n)
	} else if p.take("until") {
		d, ok := p.date()
		if !ok {
			return repeat{}, 0 // rather than repeat for ever
		}
		r.text += " until " + d
	}
	last := p.toks[p.i-1]
	if !last.ends { // "mon,lunch"
		return repeat{}, 0
	}
	return r, last.word
}

// ruleToken is a word of a rule, or a part of one between commas.
type ruleToken struct {
	text string
	word int  // how many words there are up to its own
	ends bool // it is the last part of its word
	sep  bool // a comma or semicolon follows it
}

type ruleReader struct {
	toks []ruleToken
	i    int // the next token
	now  time.Time
}

// at is the text of the token k after the next one, or "".
func (p *ruleReader) at(k int) string {
	if p.i+k < len(p.toks) {
		return p.toks[p.i+k].text
	}
	return ""
}

// take passes the given words if they come next.
func (p *ruleReader) take(words ...string) bool {
	for k, w := range words {
		if p.at(k) != w {
			return false
		}
	}
	p.i += len(words)
	return true
}

// and passes over what joins a list to its next item, and returns how many
// words that takes: 1 for "and", 0 for a comma. Without either, as in "every
// monday fri", the list is over.
func (p *ruleReader) and() (skip int, ok bool) {
	if p.at(0) == "and" {
		return 1, true
	}
	return 0, p.toks[p.i-1].sep
}

// number is the token at i as a count from 1 to 999, or 0.
func (p *ruleReader) number(i int) int {
	if i >= len(p.toks) {
		return 0
	}
	n, err := strconv.Atoi(p.toks[i].text)
	if err != nil || n < 1 || n > 999 {
		return 0
	}
	return n
}

var intervalUnits = []string{"day", "week", "month", "year"}

// nthUnit reads the token k after the next one and the one that follows as "2nd
// week", and returns the 2 and the "week". It returns 0 for anything else, also
// for "1st week", which OpenTodo doesn't count as one.
func (p *ruleReader) nthUnit(k int) (n int, unit string) {
	m, unit := ordinalRe.FindStringSubmatch(p.at(k)), strings.TrimSuffix(p.at(k+1), "s")
	if m == nil || p.toks[p.i+k].sep || !slices.Contains(intervalUnits, unit) {
		return 0, ""
	}
	if n, _ = strconv.Atoi(m[1]); n < 2 {
		return 0, ""
	}
	return n, unit
}

// ofTheMonth reports whether the token k after the next one starts "of the
// month".
func (p *ruleReader) ofTheMonth(k int) bool {
	return p.at(k) == "of" && p.at(k+1) == "the" && p.at(k+2) == "month"
}

// pattern reads what comes between "every" and the rule's ending. interval is
// true for a plain "N days", "N weeks" and so on.
func (p *ruleReader) pattern() (r repeat, interval, ok bool) {
	if d, n := yearlyDate([]string{p.at(0), p.at(1)}, p.now); n > 0 {
		p.i += n
		return repeat{"every year", func(t time.Time) bool { return t.Format("01-02") == d[5:] }, true}, true, true
	}
	n := p.number(p.i)
	if nth, _ := p.nthUnit(0); !p.ofTheMonth(2) { // "every 2nd week" is every 2 weeks
		n = max(n, nth)
	}
	if n > 0 {
		p.i++
	}
	if unit := strings.TrimSuffix(p.at(0), "s"); slices.Contains(intervalUnits, unit) && (n > 0 || unit == p.at(0)) {
		p.i++
		r.text = "every " + unit
		if n > 1 {
			r.text = fmt.Sprintf("every %d %ss", n, unit)
		}
		if p.at(0) != "on" {
			return r, true, true
		}
		start := p.i
		p.i++
		p.take("the")
		if on, ok := p.onDays(unit); ok {
			if n > 1 {
				the := ""
				if unit == "month" {
					the = "the "
				}
				on.text = r.text + " on " + the + strings.TrimPrefix(on.text, "every ")
			}
			// Only every month can be on the 15th; every other one can't.
			if n <= 1 || !monthDayRuleRe.MatchString(on.text) {
				return on, false, true
			}
		}
		p.i = start
		return r, true, true
	}
	if n > 0 { // "every 2 mondays" is no rule
		return r, false, false
	}
	if p.take("weekday") {
		return repeat{text: "every weekday", on: isWorkday}, false, true
	}
	if r, ok = p.weekdays(); ok {
		return r, false, true
	}
	r, ok = p.monthly()
	return r, false, ok
}

var monthDayRuleRe = regexp.MustCompile(`\d(st|nd|rd|th)$`)

// onDays reads the days after "every week on" or "every month on".
func (p *ruleReader) onDays(unit string) (repeat, bool) {
	switch unit {
	case "week":
		return p.weekdays()
	case "month":
		return p.monthly()
	}
	return repeat{}, false
}

// weekdays reads one or more names of weekdays: "mon, wed and fri".
func (p *ruleReader) weekdays() (repeat, bool) {
	days := map[time.Weekday]bool{}
	for {
		skip, joined := p.and()
		d, ok := weekdayNamed(p.at(skip))
		if !ok || len(days) > 0 && !joined {
			break
		}
		p.i += skip + 1
		days[d] = true
	}
	var names []string
	for i := range 7 { // Monday first
		if d := time.Weekday((i + 1) % 7); days[d] {
			names = append(names, strings.ToLower(d.String()))
		}
	}
	return repeat{text: "every " + strings.Join(names, ", "), on: func(t time.Time) bool { return days[t.Weekday()] }}, len(names) > 0
}

func weekdayNamed(w string) (time.Weekday, bool) {
	if !quickWeekdays[w] {
		return 0, false
	}
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.HasPrefix(strings.ToLower(d.String()), w[:3]) {
			return d, true
		}
	}
	return 0, false
}

func isWorkday(t time.Time) bool { return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday }

// lastOf stands for "last" where an ordinal is a number.
const lastOf = -1

var (
	ordinalWords = map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "last": lastOf}
	ordinalRe    = regexp.MustCompile(`^(\d{1,2})(?:st|nd|rd|th)$`)
)

// ordinal reads w as "2nd", "second" or "last", or returns 0.
func ordinal(w string) int {
	if m := ordinalRe.FindStringSubmatch(w); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return ordinalWords[w]
}

func ordinalText(n int) string {
	if n == lastOf {
		return "last"
	}
	suffix := "th"
	if n/10 != 1 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// monthly reads a day of the month: "last day", "2nd tuesday", "first
// weekday", "15th", "1st and 15th", or "last sunday of march", once a year.
func (p *ruleReader) monthly() (repeat, bool) {
	n := ordinal(p.at(0))
	if n == 0 {
		return repeat{}, false
	}
	what := p.at(1)
	wd, isWeekday := weekdayNamed(what)
	switch {
	case what == "day" && n == lastOf:
		p.i += 2
		p.take("of", "the", "month")
		return repeat{text: "every last day", on: func(t time.Time) bool { return t.Day() == daysIn(t) }}, true
	case (what == "weekday" || isWeekday) && n <= 4:
		p.i += 2
		counts := isWorkday
		name := "weekday"
		if isWeekday {
			counts = func(t time.Time) bool { return t.Weekday() == wd }
			name = strings.ToLower(wd.String())
		}
		r := repeat{text: "every " + ordinalText(n) + " " + name, on: func(t time.Time) bool { return isNth(t, n, counts) }}
		if m := monthOf(p.at(1)); isWeekday && m > 0 && (p.at(0) == "of" || p.at(0) == "in") {
			p.i += 2
			inMonth := r.on
			r.text += " of " + strings.ToLower(time.Month(m).String())
			r.on = func(t time.Time) bool { return t.Month() == time.Month(m) && inMonth(t) }
		} else {
			p.take("of", "the", "month")
		}
		return r, true
	case isWeekday || what == "weekday": // "every 5th friday"
		return repeat{}, false
	}
	var days []int
	for {
		skip, joined := p.and()
		m := ordinalRe.FindStringSubmatch(p.at(skip))
		if m == nil || len(days) > 0 && !joined {
			break
		}
		d, _ := strconv.Atoi(m[1])
		if _, isWeekday := weekdayNamed(p.at(skip + 1)); d < 1 || d > 31 || isWeekday || p.at(skip+1) == "weekday" {
			break // "1st, 3rd tuesday"
		}
		if _, unit := p.nthUnit(skip); unit != "" && (unit != "day" || !p.ofTheMonth(skip+2)) {
			return repeat{}, false // "2nd week of the month", "2nd and 4th week"
		}
		p.i += skip + 1
		days = append(days, d)
	}
	if len(days) == 0 {
		return repeat{}, false
	}
	if !p.take("day", "of", "the", "month") {
		p.take("of", "the", "month")
	}
	slices.Sort(days)
	days = slices.Compact(days)
	names := make([]string, len(days))
	for i, d := range days {
		names[i] = ordinalText(d)
	}
	return repeat{text: "every " + strings.Join(names, ", "), on: func(t time.Time) bool {
		// A month without that day has it on its last.
		return slices.ContainsFunc(days, func(d int) bool { return t.Day() == min(d, daysIn(t)) })
	}}, true
}

func daysIn(t time.Time) int { return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day() }

// isNth reports whether t is the nth day of its month, or the last, among
// those that counts is true for.
func isNth(t time.Time, n int, counts func(time.Time) bool) bool {
	if !counts(t) {
		return false
	}
	step, to := -1, t.Day()-1
	if n == lastOf {
		step, to, n = 1, daysIn(t)-t.Day(), 1
	}
	seen := 1
	for i := 1; i <= to; i++ {
		if counts(t.AddDate(0, 0, step*i)) {
			seen++
		}
	}
	return seen == n
}

var (
	isoDayRe = regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}$`)
	yearRe   = regexp.MustCompile(`^\d{4}$`)
)

// date reads the date after "until": 2027-01-31, 1/31, jan 31, jan 31 2028,
// tomorrow or a weekday.
func (p *ruleReader) date() (string, bool) {
	w := p.at(0)
	if w == "tomorrow" || quickWeekdays[w] {
		p.i++
		return agenda.ParseDate(w, p.now)
	}
	if isoDayRe.MatchString(w) {
		d, err := time.Parse("2006-1-2", w)
		p.i++
		return d.Format(time.DateOnly), err == nil
	}
	if w == "" {
		return "", false
	}
	d, n := yearlyDate([]string{w, p.at(1)}, p.now)
	if n == 0 {
		return "", false
	}
	p.i += n
	if y := p.at(0); n == 2 && yearRe.MatchString(y) {
		p.i++
		d = y + d[4:]
		_, err := time.Parse(time.DateOnly, d)
		return d, err == nil
	}
	return d, true
}
