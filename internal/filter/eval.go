package filter

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Env is what a query is matched in: the day, and the account's names.
type Env struct {
	Now       time.Time
	WeekStart time.Weekday // the first day of the week, for "this week"
	Labels    map[string]api.Label
	Projects  map[string]api.Project
	Sections  map[string]api.Section
	Tasks     map[string]api.Task // every task by id, to see what a task waits for
	MeID      string              // the account's id, for assigned: me
	MeNames   []string            // its name and email, which assigned: also takes
}

func (e *Env) day(offset int) string {
	return e.Now.AddDate(0, 0, offset).Format(time.DateOnly)
}

// Matcher is a query bound to an Env: Match says whether a task is listed.
type Matcher struct {
	test     func(*api.Task) bool
	state    bool
	env      *Env
	Warnings []string // names the query uses that nothing has, as OpenTodo words them
	// Unsupported is what the query needs that otclip can't look up, known
	// only once its names are bound. While it isn't empty nothing matches.
	Unsupported []string
}

// Bind looks up the query's names in env. A name that nothing has is not an
// error: it is reported in Warnings and that term matches no task.
func (q *Query) Bind(env *Env) *Matcher {
	m := &Matcher{state: q.state, env: env, test: func(*api.Task) bool { return true }}
	b := &binder{env: env, m: m}
	if len(q.unsupported) > 0 {
		m.test = func(*api.Task) bool { return false }
	} else if q.root != nil {
		m.test = q.root.bind(b)
	}
	return m
}

// Match reports whether t is listed. Deleted tasks, the records of skipped
// habit days and tasks of archived projects never are. Completed tasks are
// only when the query names a state itself, or when completed is true (the
// view's "show completed") and it doesn't.
func (m *Matcher) Match(t api.Task, completed bool) bool {
	if t.DeletedAt != nil || t.Skipped || len(m.Unsupported) > 0 {
		return false
	}
	if t.ProjectID != nil {
		if p, ok := m.env.Projects[*t.ProjectID]; ok && p.Archived {
			return false
		}
	}
	if !m.state && !completed && t.CompletedAt != nil {
		return false
	}
	return m.test(&t)
}

type binder struct {
	env *Env
	m   *Matcher
}

func (b *binder) warn(format string, args ...any) {
	w := fmt.Sprintf(format, args...)
	for _, have := range b.m.Warnings {
		if have == w {
			return
		}
	}
	b.m.Warnings = append(b.m.Warnings, w)
}

type node interface {
	bind(b *binder) func(*api.Task) bool
}

type (
	andNode struct{ l, r node }
	orNode  struct{ l, r node }
	notNode struct{ n node }
	// never stands for a term otclip can't evaluate.
	never struct{}

	labelTerm   struct{ name string }
	projectTerm struct {
		name string
		sub  bool // with its sub-projects: ##name
	}
	priorityTerm struct{ n int }
	keywordTerm  struct{ word string }
	textTerm     struct{ field, text string } // search or notes; text in lower case
	originTerm   struct{ value string }
	energyTerm   struct{ value string }
	assignedTerm struct{ name string }
	sectionTerm  struct{ name string }
	sectorTerm   struct{ value string }
	dateTerm     struct {
		field, cmp string
		date       dateExpr
	}
)

func (n andNode) bind(b *binder) func(*api.Task) bool {
	l, r := n.l.bind(b), n.r.bind(b)
	return func(t *api.Task) bool { return l(t) && r(t) }
}

func (n orNode) bind(b *binder) func(*api.Task) bool {
	l, r := n.l.bind(b), n.r.bind(b)
	return func(t *api.Task) bool { return l(t) || r(t) }
}

func (n notNode) bind(b *binder) func(*api.Task) bool {
	f := n.n.bind(b)
	return func(t *api.Task) bool { return !f(t) }
}

func (never) bind(*binder) func(*api.Task) bool { return func(*api.Task) bool { return false } }

func (n labelTerm) bind(b *binder) func(*api.Task) bool {
	names := make(map[string]string, len(b.env.Labels))
	for id, l := range b.env.Labels {
		if l.Deleted == nil {
			names[id] = l.Name
		}
	}
	ids := resolve(n.name, names)
	if len(ids) == 0 {
		b.warn("No label named %q", n.name)
	}
	return func(t *api.Task) bool {
		for _, id := range t.Labels {
			if ids[id] {
				return true
			}
		}
		return false
	}
}

func (n projectTerm) bind(b *binder) func(*api.Task) bool {
	names := make(map[string]string, len(b.env.Projects))
	for id, p := range b.env.Projects {
		if p.Deleted == nil {
			names[id] = p.Name
		}
	}
	ids := resolve(n.name, names)
	if len(ids) == 0 {
		b.warn("No project named %q", n.name)
	}
	if n.sub {
		// Its sub-projects, at any depth: every project with one of ids up its line.
		for id := range b.env.Projects {
			seen := map[string]bool{id: true}
			for up := b.env.Projects[id].ParentID; up != nil && !seen[*up]; up = b.env.Projects[*up].ParentID {
				if ids[*up] {
					ids[id] = true
					break
				}
				seen[*up] = true
			}
		}
	}
	return func(t *api.Task) bool { return t.ProjectID != nil && ids[*t.ProjectID] }
}

func (n sectionTerm) bind(b *binder) func(*api.Task) bool {
	names := make(map[string]string, len(b.env.Sections))
	for id, s := range b.env.Sections {
		if s.Deleted == nil {
			names[id] = s.Name
		}
	}
	ids := resolve(n.name, names)
	if len(ids) == 0 {
		b.warn("No section named %q", n.name)
	}
	return func(t *api.Task) bool { return inSection(b.env, t) && ids[*t.SectionID] }
}

// inSection reports whether t is in a section that exists and belongs to its
// project.
func inSection(env *Env, t *api.Task) bool {
	if t.SectionID == nil || *t.SectionID == "" || t.ProjectID == nil {
		return false
	}
	s, ok := env.Sections[*t.SectionID]
	return ok && s.Deleted == nil && s.ProjectID == *t.ProjectID
}

func (n priorityTerm) bind(*binder) func(*api.Task) bool {
	return func(t *api.Task) bool {
		p := t.Priority
		if p < 1 || p > 4 {
			p = 4
		}
		return p == n.n
	}
}

func (n textTerm) bind(*binder) func(*api.Task) bool {
	return func(t *api.Task) bool {
		if strings.Contains(strings.ToLower(t.Description), n.text) {
			return true
		}
		return n.field == "search" && strings.Contains(strings.ToLower(t.Title), n.text)
	}
}

func (n originTerm) bind(*binder) func(*api.Task) bool {
	return func(t *api.Task) bool {
		if t.Origin == nil {
			return false
		}
		if t.Origin.Provider != "" {
			return strings.EqualFold(t.Origin.Provider, n.value)
		}
		return strings.EqualFold(t.Origin.Kind, n.value)
	}
}

func (n energyTerm) bind(*binder) func(*api.Task) bool {
	return func(t *api.Task) bool { return t.Energy != nil && strings.EqualFold(*t.Energy, n.value) }
}

func (n assignedTerm) bind(b *binder) func(*api.Task) bool {
	me := n.name == "me"
	for _, name := range b.env.MeNames {
		me = me || (name != "" && strings.EqualFold(name, n.name))
	}
	if !me {
		// otclip knows no one's name but the account's own. Matching nothing
		// here would list the wrong tasks for "!assigned: sam", so the whole
		// query is one otclip can't show.
		const what = "other members by name"
		if !slices.Contains(b.m.Unsupported, what) {
			b.m.Unsupported = append(b.m.Unsupported, what)
		}
		return func(*api.Task) bool { return false }
	}
	id := b.env.MeID
	return func(t *api.Task) bool { return id != "" && t.AssigneeID != nil && *t.AssigneeID == id }
}

func (n sectorTerm) bind(b *binder) func(*api.Task) bool {
	want := n.value
	now := b.env.Now
	switch want {
	case "this week":
		want = weekSector(now)
	case "next week":
		want = weekSector(now.AddDate(0, 0, 7))
	case "this month":
		want = now.Format("2006-01")
	case "next month":
		want = firstOfMonth(now).AddDate(0, 1, 0).Format("2006-01")
	case "this quarter":
		want = quarterSector(now)
	case "next quarter":
		want = quarterSector(firstOfMonth(now).AddDate(0, 3, 0))
	}
	return func(t *api.Task) bool { return t.Sector != nil && strings.EqualFold(*t.Sector, want) }
}

func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

func weekSector(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

func quarterSector(t time.Time) string {
	return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())-1)/3+1)
}

// carried reports whether a sector's period ended before the current one of
// its kind: an earlier week, month or quarter.
func carried(sector string, now time.Time) bool {
	s := strings.ToUpper(sector)
	switch {
	case strings.Contains(s, "-W"):
		return s < weekSector(now)
	case strings.Contains(s, "-Q"):
		return s < quarterSector(now)
	case len(s) == len("2006-01"):
		return s < now.Format("2006-01")
	}
	return false
}

func (n keywordTerm) bind(b *binder) func(*api.Task) bool {
	env := b.env
	today, tomorrow := env.day(0), env.day(1)
	switch n.word {
	case "overdue":
		return func(t *api.Task) bool { return t.Due != nil && t.Due.Date < today }
	case "today":
		return func(t *api.Task) bool { return t.Due != nil && t.Due.Date == today }
	case "tomorrow":
		return func(t *api.Task) bool { return t.Due != nil && t.Due.Date == tomorrow }
	case "no date":
		return func(t *api.Task) bool { return t.Due == nil }
	case "no time":
		return func(t *api.Task) bool { return t.Due != nil && t.Due.Time == "" }
	case "no deadline":
		return func(t *api.Task) bool { return t.Deadline == nil || *t.Deadline == "" }
	case "no start":
		return func(t *api.Task) bool { return t.Start == nil || *t.Start == "" }
	case "no project":
		return func(t *api.Task) bool { return t.ProjectID == nil || *t.ProjectID == "" }
	case "area":
		return func(t *api.Task) bool {
			return t.ProjectID != nil && env.Projects[*t.ProjectID].FlowMode == api.FlowArea
		}
	case "no labels":
		return func(t *api.Task) bool {
			for _, id := range t.Labels {
				if l, ok := env.Labels[id]; ok && l.Deleted == nil {
					return false
				}
			}
			return true
		}
	case "no section":
		return func(t *api.Task) bool { return !inSection(env, t) }
	case "subtask":
		return func(t *api.Task) bool { return t.ParentID != nil && *t.ParentID != "" }
	case "completed":
		return func(t *api.Task) bool { return t.CompletedAt != nil }
	case "open":
		return func(t *api.Task) bool { return t.CompletedAt == nil }
	case "someday":
		return func(t *api.Task) bool { return t.Start != nil && *t.Start == "someday" }
	case "deferred":
		return func(t *api.Task) bool { return t.Start != nil && isoDate.MatchString(*t.Start) && *t.Start > today }
	case "evening":
		return func(t *api.Task) bool { return t.Evening }
	case "morning", "afternoon":
		return func(t *api.Task) bool { return !t.Evening && t.DayPart != nil && *t.DayPart == n.word }
	case "blocked", "unblocked":
		blocked := func(t *api.Task) bool {
			for _, id := range t.BlockedBy {
				if w, ok := env.Tasks[id]; ok && w.CompletedAt == nil && w.DeletedAt == nil {
					return true
				}
			}
			return false
		}
		if n.word == "blocked" {
			return blocked
		}
		return func(t *api.Task) bool { return !blocked(t) }
	case "habit":
		return func(t *api.Task) bool { return t.Habit && t.IsSeries() }
	case "recurring":
		return func(t *api.Task) bool { return t.IsSeries() }
	case "origin":
		return func(t *api.Task) bool { return t.Origin != nil }
	case "no origin":
		return func(t *api.Task) bool { return t.Origin == nil }
	case "energy":
		return func(t *api.Task) bool { return t.Energy != nil && *t.Energy != "" }
	case "no energy":
		return func(t *api.Task) bool { return t.Energy == nil || *t.Energy == "" }
	case "notes":
		return func(t *api.Task) bool { return strings.TrimSpace(t.Description) != "" }
	case "no notes":
		return func(t *api.Task) bool { return strings.TrimSpace(t.Description) == "" }
	case "sector":
		return func(t *api.Task) bool { return t.Sector != nil && *t.Sector != "" }
	case "no sector":
		return func(t *api.Task) bool { return t.Sector == nil || *t.Sector == "" }
	case "carried":
		return func(t *api.Task) bool { return t.Sector != nil && carried(*t.Sector, env.Now) }
	case "assigned":
		return func(t *api.Task) bool { return t.AssigneeID != nil && *t.AssigneeID != "" }
	case "unassigned":
		return func(t *api.Task) bool { return t.AssigneeID == nil || *t.AssigneeID == "" }
	}
	return func(*api.Task) bool { return false }
}

// span is the first and last day a date expression stands for, on env's day.
func (d dateExpr) span(env *Env) (from, to string) {
	now := env.Now
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch d.kind {
	case "date":
		return d.date, d.date
	case "weekday": // the next such day, today included
		n := (int(d.wd) - int(now.Weekday()) + 7) % 7
		return env.day(n), env.day(n)
	case "week":
		back := (int(now.Weekday()) - int(env.WeekStart) + 7) % 7
		first := now.AddDate(0, 0, -back+7*d.n)
		return day(first), day(first.AddDate(0, 0, 6))
	case "month":
		first := firstOfMonth(now).AddDate(0, d.n, 0)
		return day(first), day(first.AddDate(0, 1, -1))
	}
	return env.day(d.n), env.day(d.n)
}

func (n dateTerm) bind(b *binder) func(*api.Task) bool {
	from, to := n.date.span(b.env)
	loc := b.env.Now.Location()
	localDay := func(ms int64) string { return time.UnixMilli(ms).In(loc).Format(time.DateOnly) }
	value := func(t *api.Task) string {
		switch n.field {
		case "due":
			if t.Due != nil {
				return t.Due.Date
			}
		case "deadline":
			if t.Deadline != nil {
				return *t.Deadline
			}
		case "start":
			if t.Start != nil && isoDate.MatchString(*t.Start) {
				return *t.Start
			}
		case "created":
			if t.CreatedAt > 0 {
				return localDay(t.CreatedAt)
			}
		case "completed":
			if t.CompletedAt != nil {
				return localDay(*t.CompletedAt)
			}
		}
		return ""
	}
	return func(t *api.Task) bool {
		v := value(t)
		if v == "" {
			return false // a task without that date never matches
		}
		switch n.cmp {
		case "<":
			return v < from
		case "<=":
			return v <= to
		case ">":
			return v > to
		case ">=":
			return v >= from
		}
		return v >= from && v <= to // =: on that day, or within the period
	}
}

// resolve returns the ids, of names by id, that a name in a query stands
// for. Case doesn't count. A name that is exactly one of them means that one;
// otherwise * stands for any run of characters, \* for a star and \\ for a
// backslash.
func resolve(name string, names map[string]string) map[string]bool {
	ids := map[string]bool{}
	for id, n := range names {
		if strings.EqualFold(n, name) {
			ids[id] = true
		}
	}
	if len(ids) > 0 {
		return ids
	}
	parts := pattern(name)
	for id, n := range names {
		if matchParts(parts, strings.ToLower(n)) {
			ids[id] = true
		}
	}
	return ids
}

// pattern splits a name at its unescaped stars, reading its escapes, in
// lower case: "to\*do*" is ["to*do", ""].
func pattern(name string) []string {
	var parts []string
	var cur strings.Builder
	rs := []rune(name)
	for i := 0; i < len(rs); i++ {
		switch {
		case rs[i] == '\\' && i+1 < len(rs) && (rs[i+1] == '*' || rs[i+1] == '\\'):
			cur.WriteRune(rs[i+1])
			i++
		case rs[i] == '*':
			parts = append(parts, strings.ToLower(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(rs[i])
		}
	}
	return append(parts, strings.ToLower(cur.String()))
}

// matchParts reports whether s is the parts in order, with anything, or
// nothing, between them.
func matchParts(parts []string, s string) bool {
	if len(parts) == 1 {
		return s == parts[0]
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return strings.HasSuffix(s, last)
}
