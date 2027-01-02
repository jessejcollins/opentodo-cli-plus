// Package filter reads OpenTodo's filter queries, the language of its saved
// views, and matches tasks against them:
//
//	@work & due <= tomorrow & (p1 | p2)
//
// OpenTodo evaluates a view's query on each device, so a client that shows
// views has to read the language itself. This is otclip's own reader, written
// from the grammar in OpenTodo's documentation (docs/filters.md). Terms that
// need data otclip doesn't load (tracked time, custom fields, workspaces,
// members, desk requests, billing, sequential flows) parse, and are reported
// by Query.Unsupported, so a view that uses one says so and is never shown
// with wrong results.
package filter

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The limits OpenTodo sets on a query.
const (
	maxLength = 4096
	maxDepth  = 64
)

// Error is a query that doesn't follow the grammar. Its message reads like
// OpenTodo's, with positions counted in characters from 1.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func errAt(pos int, format string, args ...any) *Error {
	return &Error{Msg: fmt.Sprintf(format, args...) + fmt.Sprintf(" at position %d", pos)}
}

// Query is a parsed filter query.
type Query struct {
	root        node     // nil for an empty query, which matches every task
	state       bool     // it names a state: completed, open or a completion date
	unsupported []string // what it uses that otclip can't evaluate
}

// NamesState reports whether the query says which tasks it wants by state,
// with completed, open or a completion date. Without one a query matches
// open tasks only.
func (q *Query) NamesState() bool { return q.state }

// Unsupported lists the things the query uses that otclip can't evaluate,
// such as "tracked time", each once. A query with any matches nothing.
func (q *Query) Unsupported() []string { return q.unsupported }

type tokKind int

const (
	tEOF tokKind = iota
	tWord
	tQuoted
	tAnd
	tOr
	tNot
	tLParen
	tRParen
	tCmp
)

type token struct {
	kind tokKind
	text string // a word as typed; a quoted string without its quotes, \" and \\ read
	raw  string // a quoted string with only \" read, for names, which read \\ and \* themselves
	pos  int    // 1-based, in characters
	adj  bool   // no space before it
}

func isOp(r rune) bool { return strings.ContainsRune(`&|!()<>=`, r) }

func lex(query string) ([]token, error) {
	rs := []rune(query)
	var toks []token
	i := 0
	for i < len(rs) {
		r := rs[i]
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			i++
			continue
		}
		tok := token{pos: i + 1, adj: i > 0 && !strings.ContainsRune(" \t\n\r", rs[i-1])}
		switch {
		case r == '&':
			tok.kind, tok.text = tAnd, "&"
			i++
		case r == '|':
			tok.kind, tok.text = tOr, "|"
			i++
		case r == '!':
			tok.kind, tok.text = tNot, "!"
			i++
		case r == '(':
			tok.kind, tok.text = tLParen, "("
			i++
		case r == ')':
			tok.kind, tok.text = tRParen, ")"
			i++
		case r == '<' || r == '>' || r == '=':
			tok.kind, tok.text = tCmp, string(r)
			i++
			if r != '=' && i < len(rs) && rs[i] == '=' {
				tok.text += "="
				i++
			}
		case r == '"':
			var text, raw strings.Builder
			i++
			closed := false
			for i < len(rs) {
				if rs[i] == '\\' && i+1 < len(rs) && (rs[i+1] == '"' || rs[i+1] == '\\') {
					text.WriteRune(rs[i+1])
					if rs[i+1] == '\\' {
						raw.WriteRune('\\')
					}
					raw.WriteRune(rs[i+1])
					i += 2
					continue
				}
				if rs[i] == '"' {
					closed = true
					i++
					break
				}
				text.WriteRune(rs[i])
				raw.WriteRune(rs[i])
				i++
			}
			if !closed {
				return nil, &Error{Msg: `Missing closing " at end of query`}
			}
			tok.kind, tok.text, tok.raw = tQuoted, text.String(), raw.String()
		default:
			start := i
			for i < len(rs) && !strings.ContainsRune(" \t\n\r\"", rs[i]) && !isOp(rs[i]) {
				i++
			}
			tok.kind, tok.text = tWord, string(rs[start:i])
			tok.raw = tok.text
		}
		toks = append(toks, tok)
	}
	return append(toks, token{kind: tEOF, pos: len(rs) + 1}), nil
}

// Parse reads a filter query. An empty query matches every task.
func Parse(query string) (*Query, error) {
	if n := len([]rune(query)); n > maxLength {
		return nil, &Error{Msg: fmt.Sprintf("Query is too long: %d characters, at most %d", n, maxLength)}
	}
	toks, err := lex(query)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks, q: &Query{}}
	if p.peek().kind == tEOF {
		return p.q, nil
	}
	root, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	switch t := p.peek(); t.kind {
	case tEOF:
	case tRParen:
		return nil, errAt(t.pos, `Unexpected ")"`)
	default:
		return nil, errAt(t.pos, `Expected "&" or "|" before %q`, t.text)
	}
	p.q.root = root
	return p.q, nil
}

type parser struct {
	toks  []token
	i     int
	depth int
	q     *Query
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

// word reports whether the next token is the word w, ignoring case.
func (p *parser) word(w string) bool {
	t := p.peek()
	return t.kind == tWord && strings.EqualFold(t.text, w)
}

func (p *parser) unsupported(what string) node {
	for _, u := range p.q.unsupported {
		if u == what {
			return never{}
		}
	}
	p.q.unsupported = append(p.q.unsupported, what)
	return never{}
}

func (p *parser) parseOr() (node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tOr {
		op := p.next()
		right, err := p.operand(op)
		if err != nil {
			return nil, err
		}
		left = orNode{left, right}
	}
	return left, nil
}

func (p *parser) parseAnd() (node, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tAnd {
		op := p.next()
		if t := p.peek(); t.kind == tEOF || t.kind == tAnd || t.kind == tOr || t.kind == tRParen {
			return nil, errAt(op.pos, `Expected a term after %q`, op.text)
		}
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = andNode{left, right}
	}
	return left, nil
}

// operand parses what follows the operator op, an and-expression.
func (p *parser) operand(op token) (node, error) {
	if t := p.peek(); t.kind == tEOF || t.kind == tAnd || t.kind == tOr || t.kind == tRParen {
		return nil, errAt(op.pos, `Expected a term after %q`, op.text)
	}
	return p.parseAnd()
}

func (p *parser) parseNot() (node, error) {
	t := p.peek()
	switch t.kind {
	case tNot, tLParen:
		p.next()
		p.depth++
		defer func() { p.depth-- }()
		if p.depth > maxDepth {
			return nil, &Error{Msg: fmt.Sprintf(`Too deeply nested at position %d; use at most %d levels of "(" and "!"`, t.pos, maxDepth)}
		}
		if t.kind == tNot {
			if nt := p.peek(); nt.kind == tEOF || nt.kind == tAnd || nt.kind == tOr || nt.kind == tRParen {
				return nil, errAt(t.pos, `Expected a term after "!"`)
			}
			inner, err := p.parseNot()
			if err != nil {
				return nil, err
			}
			return notNode{inner}, nil
		}
		if nt := p.peek(); nt.kind == tEOF || nt.kind == tRParen {
			return nil, errAt(t.pos, `Expected a term after "("`)
		}
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			if e := p.peek(); e.kind != tEOF {
				return nil, errAt(e.pos, `Expected "&" or "|" before %q`, e.text)
			}
			return nil, &Error{Msg: `Missing ")" at end of query`}
		}
		p.next()
		return inner, nil
	case tWord, tQuoted:
		return p.parseTerm()
	case tCmp:
		return nil, errAt(t.pos, `Expected a term before %q`, t.text)
	case tEOF:
		return nil, &Error{Msg: "Expected a term at end of query"}
	default:
		return nil, errAt(t.pos, `Expected a term before %q`, t.text)
	}
}

var priorityRe = regexp.MustCompile(`^(?i)p(\d+)$`)

// colonTerms are the terms written name: value.
var colonTerms = map[string]bool{
	"search": true, "notes": true, "origin": true, "energy": true, "request": true,
	"assigned": true, "sector": true, "section": true, "workspace": true,
}

var dateFields = map[string]bool{"due": true, "created": true, "deadline": true, "start": true, "completed": true}

func (p *parser) parseTerm() (node, error) {
	t := p.next()
	if t.kind == tQuoted {
		// Only a custom field is named in quotes.
		if p.peek().kind != tCmp {
			return nil, errAt(t.pos, `Unknown term %q`, t.text)
		}
		return p.customField()
	}
	w := strings.ToLower(t.text)
	switch {
	case strings.HasPrefix(w, "@"):
		name, err := p.name(t, t.raw[1:], "a label name")
		if err != nil {
			return nil, err
		}
		return labelTerm{name}, nil
	case strings.HasPrefix(w, "##"):
		name, err := p.name(t, t.raw[2:], "a project name")
		if err != nil {
			return nil, err
		}
		return projectTerm{name: name, sub: true}, nil
	case strings.HasPrefix(w, "#"):
		name, err := p.name(t, t.raw[1:], "a project name")
		if err != nil {
			return nil, err
		}
		return projectTerm{name: name}, nil
	}
	if m := priorityRe.FindStringSubmatch(w); m != nil && p.peek().kind != tCmp {
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > 4 || len(m[1]) != 1 {
			return nil, errAt(t.pos, "Priority must be p1, p2, p3 or p4")
		}
		return priorityTerm{n}, nil
	}
	// name: value, written with or without a space after the colon.
	if i := strings.Index(w, ":"); i > 0 && colonTerms[w[:i]] {
		return p.colonTerm(t, w[:i], t.text[i+1:])
	}
	if dateFields[w] {
		if p.peek().kind == tCmp || p.word("before") || p.word("after") {
			return p.dateTerm(t, w)
		}
		if w == "completed" {
			p.q.state = true
			return keywordTerm{"completed"}, nil
		}
		return nil, errAt(t.pos, `Expected a comparison (<, <=, =, >=, >, before or after) after %q`, t.text)
	}
	switch w {
	case "open":
		p.q.state = true
		return keywordTerm{"open"}, nil
	case "overdue", "today", "tomorrow", "subtask", "someday", "deferred", "evening", "morning", "afternoon",
		"blocked", "unblocked", "habit", "recurring", "origin", "energy", "notes", "sector", "carried",
		"assigned", "unassigned", "area":
		return keywordTerm{w}, nil
	case "available":
		return p.unsupported("available tasks"), nil
	case "billable":
		return p.unsupported("billable time"), nil
	case "request":
		return p.unsupported("desk requests"), nil
	case "tracked":
		return p.tracked()
	case "no":
		return p.noTerm(t)
	}
	if p.peek().kind == tCmp {
		return p.customField()
	}
	return nil, errAt(t.pos, `Unknown term %q`, t.text)
}

// name reads the name of a label or project: the rest of the word, or the
// quoted string right after it.
func (p *parser) name(t token, rest, what string) (string, error) {
	if rest != "" {
		return rest, nil
	}
	if q := p.peek(); q.kind == tQuoted && q.adj {
		p.next()
		return q.raw, nil
	}
	return "", errAt(t.pos, "Expected %s after %q", what, t.text)
}

// value reads the text of a name: value term, given what followed the colon
// in the same word.
func (p *parser) value(rest string) (tok token, ok bool) {
	if rest != "" {
		return token{kind: tWord, text: rest, raw: rest}, true
	}
	if v := p.peek(); v.kind == tWord || v.kind == tQuoted {
		return p.next(), true
	}
	return token{}, false
}

func (p *parser) colonTerm(t token, name, rest string) (node, error) {
	v, ok := p.value(rest)
	label := name + ":"
	switch name {
	case "search", "notes":
		if !ok {
			return nil, errAt(t.pos, `Expected text after %q`, label)
		}
		return textTerm{field: name, text: strings.ToLower(v.text)}, nil
	case "origin":
		if !ok {
			return nil, errAt(t.pos, `Expected a value after %q`, label)
		}
		return originTerm{strings.ToLower(v.text)}, nil
	case "energy":
		e := strings.ToLower(v.text)
		if !ok || (e != "deep" && e != "medium" && e != "low" && e != "minimal") {
			return nil, errAt(t.pos, "Energy must be deep, medium, low or minimal")
		}
		return energyTerm{e}, nil
	case "request":
		s := strings.ToLower(v.text)
		if !ok || !strings.Contains(" new open waiting resolved closed ", " "+s+" ") {
			return nil, errAt(t.pos, "Request status must be new, open, waiting, resolved or closed")
		}
		return p.unsupported("desk requests"), nil
	case "assigned":
		if !ok {
			return nil, errAt(t.pos, `Expected a name after %q`, label)
		}
		return assignedTerm{strings.ToLower(v.text)}, nil
	case "section":
		if !ok {
			return nil, errAt(t.pos, `Expected a section name after %q`, label)
		}
		return sectionTerm{v.raw}, nil
	case "workspace":
		if !ok {
			return nil, errAt(t.pos, `Expected a workspace name after %q`, label)
		}
		return p.unsupported("workspaces"), nil
	default: // sector
		val := v.text
		if ok && v.kind == tWord && (strings.EqualFold(val, "this") || strings.EqualFold(val, "next")) {
			if u := p.peek(); u.kind == tWord {
				val += " " + p.next().text
			}
		}
		s, valid := sectorValue(val)
		if !ok || !valid {
			return nil, &Error{Msg: fmt.Sprintf(`Unknown time sector %q at position %d; use this week, next week, this month, next month, this quarter, next quarter or a period such as 2026-W44`, val, t.pos)}
		}
		return sectorTerm{s}, nil
	}
}

var sectorRe = regexp.MustCompile(`^(\d{4})-(W(\d{2})|(\d{2})|Q([1-4]))$`)

// sectorValue reads a sector: "this week" and its like, with a space or a
// hyphen, kept as words to be named on the day the query runs, or a period.
func sectorValue(s string) (string, bool) {
	rel := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "-", " "))
	switch rel {
	case "this week", "next week", "this month", "next month", "this quarter", "next quarter":
		return rel, true
	}
	m := sectorRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil {
		return "", false
	}
	if m[3] != "" {
		if n, _ := strconv.Atoi(m[3]); n < 1 || n > 53 {
			return "", false
		}
	}
	if m[4] != "" {
		if n, _ := strconv.Atoi(m[4]); n < 1 || n > 12 {
			return "", false
		}
	}
	return m[0], true
}

func (p *parser) noTerm(t token) (node, error) {
	v := p.peek()
	if v.kind == tWord {
		switch w := strings.ToLower(v.text); w {
		case "date", "project", "labels", "time", "deadline", "start", "origin", "energy", "notes", "sector", "section":
			p.next()
			return keywordTerm{"no " + w}, nil
		}
	}
	if v.kind == tWord || v.kind == tQuoted {
		p.next()
		return p.unsupported("custom fields"), nil
	}
	return nil, errAt(t.pos, `Expected "date", "project", "labels", "time", "deadline", "start", "origin" or a field name after "no"`)
}

// tracked reads tracked, tracked occurrence and their comparisons with a
// duration. otclip doesn't load time entries, so it only checks the form.
func (p *parser) tracked() (node, error) {
	if p.word("occurrence") {
		p.next()
	}
	if p.peek().kind == tCmp {
		op := p.next()
		d := p.peek()
		if d.kind != tWord || !durationRe.MatchString(strings.ToLower(d.text)) {
			return nil, errAt(d.pos, `Expected a duration such as 30m or 1h30 after %q`, op.text)
		}
		p.next()
		if u := p.peek(); u.kind == tWord && unitRe.MatchString(strings.ToLower(u.text)) && !strings.ContainsAny(d.text, "hm") {
			p.next() // "30 min"
		}
	}
	return p.unsupported("tracked time"), nil
}

var (
	durationRe = regexp.MustCompile(`^(\d+(m|min|mins|minutes)?|\d+(\.\d+)?h(\d+(m|min)?)?)$`)
	unitRe     = regexp.MustCompile(`^(m|min|mins|minutes|h)$`)
)

// customField reads name cmp value. otclip doesn't load field definitions,
// so it only checks the form.
func (p *parser) customField() (node, error) {
	op := p.next()
	if v := p.peek(); v.kind != tWord && v.kind != tQuoted {
		return nil, errAt(op.pos, `Expected a value after %q`, op.text)
	}
	// A date may take several words ("3 days ago"); anything else is one.
	if save := p.i; p.peek().kind == tQuoted {
		p.next()
	} else if _, err := p.parseDate(op); err != nil {
		p.i = save
		p.next()
	}
	return p.unsupported("custom fields"), nil
}

func (p *parser) dateTerm(t token, field string) (node, error) {
	op := p.next()
	cmp := op.text
	switch strings.ToLower(cmp) {
	case "before":
		cmp = "<"
	case "after":
		cmp = ">"
	}
	d, err := p.parseDate(op)
	if err != nil {
		return nil, err
	}
	if field == "completed" {
		p.q.state = true
	}
	return dateTerm{field: field, cmp: cmp, date: d}, nil
}

// dateExpr is a day or a period, named when the query runs.
type dateExpr struct {
	kind string // day, weekday, date, week, month
	n    int    // days from today, or weeks or months from this one
	wd   time.Weekday
	date string // YYYY-MM-DD
}

var weekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday,
	"thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday,
}

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// parseDate reads the date after the comparison op.
func (p *parser) parseDate(op token) (dateExpr, error) {
	t := p.peek()
	if t.kind != tWord {
		return dateExpr{}, errAt(op.pos, `Expected a date after %q`, op.text)
	}
	w := strings.ToLower(t.text)
	switch w {
	case "today":
		p.next()
		return dateExpr{kind: "day"}, nil
	case "tomorrow":
		p.next()
		return dateExpr{kind: "day", n: 1}, nil
	case "yesterday":
		p.next()
		return dateExpr{kind: "day", n: -1}, nil
	case "this", "last", "next":
		p.next()
		n := map[string]int{"this": 0, "last": -1, "next": 1}[w]
		switch u := p.peek(); {
		case u.kind == tWord && strings.EqualFold(u.text, "week"):
			p.next()
			return dateExpr{kind: "week", n: n}, nil
		case u.kind == tWord && strings.EqualFold(u.text, "month"):
			p.next()
			return dateExpr{kind: "month", n: n}, nil
		}
		return dateExpr{}, errAt(t.pos, `Expected "week" or "month" after %q`, t.text)
	}
	if wd, ok := weekdays[w]; ok {
		p.next()
		return dateExpr{kind: "weekday", wd: wd}, nil
	}
	if isoDate.MatchString(w) {
		if _, err := time.Parse(time.DateOnly, w); err != nil {
			return dateExpr{}, errAt(t.pos, `%q is not a date`, t.text)
		}
		p.next()
		return dateExpr{kind: "date", date: w}, nil
	}
	if n, err := strconv.Atoi(w); err == nil && n >= 0 {
		p.next()
		u := p.peek()
		unit := strings.ToLower(u.text)
		if u.kind != tWord {
			unit = ""
		}
		switch unit {
		case "day", "days":
			p.next()
			if p.word("ago") {
				p.next()
				return dateExpr{kind: "day", n: -n}, nil
			}
			return dateExpr{kind: "day", n: n}, nil
		case "week", "weeks", "month", "months":
			p.next()
			if !p.word("ago") {
				return dateExpr{}, errAt(u.pos, `Expected "ago" after %q`, u.text)
			}
			p.next()
			return dateExpr{kind: strings.TrimSuffix(unit, "s"), n: -n}, nil
		}
		return dateExpr{}, errAt(t.pos, `Expected "days", "weeks" or "months" after %q`, t.text)
	}
	return dateExpr{}, errAt(t.pos, `%q is not a date`, t.text)
}
