package filter

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

func ptr[T any](v T) *T { return &v }

// The messages OpenTodo's documentation gives for queries that don't parse.
func TestParseErrors(t *testing.T) {
	for query, want := range map[string]string{
		`@errand &`:           `Expected a term after "&" at position 9`,
		`(p1 | p2`:            `Missing ")" at end of query`,
		`@work p1`:            `Expected "&" or "|" before "p1" at position 7`,
		`p1 & urgent`:         `Unknown term "urgent" at position 6`,
		`p5`:                  `Priority must be p1, p2, p3 or p4 at position 1`,
		`due today`:           `Expected a comparison (<, <=, =, >=, >, before or after) after "due" at position 1`,
		`due > 7`:             `Expected "days", "weeks" or "months" after "7" at position 7`,
		`due = last year`:     `Expected "week" or "month" after "last" at position 7`,
		`completed > 2 weeks`: `Expected "ago" after "weeks" at position 15`,
		`no &`:                `Expected "date", "project", "labels", "time", "deadline", "start", "origin" or a field name after "no" at position 1`,
		`cost >`:              `Expected a value after ">" at position 6`,
		`tracked > soon`:      `Expected a duration such as 30m or 1h30 after ">" at position 11`,
		`workspace: & p1`:     `Expected a workspace name after "workspace:" at position 1`,
		`section: & p1`:       `Expected a section name after "section:" at position 1`,
		`energy: high`:        `Energy must be deep, medium, low or minimal at position 1`,
		`request: done`:       `Request status must be new, open, waiting, resolved or closed at position 1`,
		`sector: 2026-W60`:    `Unknown time sector "2026-W60" at position 1; use this week, next week, this month, next month, this quarter, next quarter or a period such as 2026-W44`,
		`notes: & p1`:         `Expected text after "notes:" at position 1`,
		`p1 |`:                `Expected a term after "|" at position 4`,
		`!`:                   `Expected a term after "!" at position 1`,
		`p1)`:                 `Unexpected ")" at position 3`,
		`@"open`:              `Missing closing " at end of query`,
		`due = 2026-02-30`:    `"2026-02-30" is not a date at position 7`,
	} {
		if _, err := Parse(query); err == nil || err.Error() != want {
			t.Errorf("Parse(%q)\n  got  %v\n  want %s", query, err, want)
		}
	}
	if _, err := Parse(strings.Repeat("p1 & ", 900) + "p1"); err == nil || err.Error() != "Query is too long: 4502 characters, at most 4096" {
		t.Errorf("a long query: %v", err)
	}
	if _, err := Parse(strings.Repeat("(", 65) + "p1" + strings.Repeat(")", 65)); err == nil ||
		err.Error() != `Too deeply nested at position 65; use at most 64 levels of "(" and "!"` {
		t.Errorf("a deep query: %v", err)
	}
	if _, err := Parse(strings.Repeat("(p1) & ", 200) + "(p1)"); err != nil {
		t.Errorf("siblings count once: %v", err)
	}
}

// Every example in OpenTodo's documentation parses.
func TestParseExamples(t *testing.T) {
	for _, query := range []string{
		`@work & due <= tomorrow & p1`, `overdue & no project`, `(@errand | @call) & !#Work`,
		`##Work & due <= 6 days`, `#"Client A" & @"follow up"`, `created > 7 days ago & no date`,
		`due = friday & (p1 | p2)`, `search: "oat milk" | search: groceries`, `#Home & subtask & completed`,
		`due before 2026-12-01 & no labels & no time & !today`, `deadline <= 6 days & no date`,
		`@waiting & !someday`, `blocked`, `unblocked & today`, `habit & due <= today`, `completed = last week`,
		`##Work & completed >= this month & (p1 | p2)`, `#"Home renovation" & cost > 1000 & "Order date" <= friday`,
		`status = "Quote" & no client`, `origin: github & open`, `(origin: url | origin: email) & no project`,
		`tracked`, `tracked > 1h & due <= today`, `!tracked & #Work`,
		`(workspace: Home | workspace: Work) & due = this week`, `workspace: "Side projects" & p1`,
		`available & @phone`, `energy: low & unblocked & today`, `notes & #Renovation`, `no notes & p1`,
		`assigned: me | unassigned`, `section: Review | section: Backlog`, `tracked occurrence > 30m & no date`,
		`##backlog* & p1`, `due<=tomorrow`, `sector: this week | sector: next-quarter | sector: 2026-Q4`,
		`tracked >= 1h30 | tracked < 1.5h | tracked = 0 | tracked <= 30 min`, `paid = true & cost <= 99.5`,
		`"Order date" = 3 days ago`, `recurring & open`, `no section | carried`, ``, `   `,
	} {
		if _, err := Parse(query); err != nil {
			t.Errorf("Parse(%q): %v", query, err)
		}
	}
	for query, want := range map[string]string{
		`@work & p1`:                  "",
		`tracked > 1h & due <= today`: "tracked time",
		`cost > 100 & no client`:      "custom fields",
		`workspace: Home & tracked`:   "workspaces,tracked time",
		`available | billable`:        "available tasks,billable time",
		`request | request: new`:      "desk requests",
	} {
		q, err := Parse(query)
		if err != nil {
			t.Fatalf("Parse(%q): %v", query, err)
		}
		if got := strings.Join(q.Unsupported(), ","); got != want {
			t.Errorf("Parse(%q).Unsupported() = %q, want %q", query, got, want)
		}
	}
	for query, want := range map[string]bool{
		`p1`: false, `p1 & completed`: true, `open | p2`: true, `completed >= this week`: true, `due <= today`: false,
	} {
		if q, _ := Parse(query); q.NamesState() != want {
			t.Errorf("Parse(%q).NamesState() = %v", query, !want)
		}
	}
}

// Friday 16 October 2026, the day of the documentation's period examples.
var now = time.Date(2026, 10, 16, 9, 0, 0, 0, time.UTC)

func ms(day string) int64 {
	d, _ := time.Parse(time.DateOnly, day)
	return d.Add(12 * time.Hour).UnixMilli()
}

func env() *Env {
	tasks := []api.Task{
		{ID: "milk", Title: "Buy oat milk", Due: &api.Due{Date: "2026-10-16"}, Labels: []string{"errand"}, Priority: 4, CreatedAt: ms("2026-10-12")},
		{ID: "report", Title: "Write the report", Due: &api.Due{Date: "2026-10-17", Time: "09:00"}, ProjectID: ptr("work"), Labels: []string{"work"}, Priority: 1,
			Description: "Ask the permit office first.", Deadline: ptr("2026-10-20"), CreatedAt: ms("2026-10-01"), Energy: ptr("deep")},
		{ID: "invoice", Title: "Send the invoice", Due: &api.Due{Date: "2026-10-09"}, ProjectID: ptr("client"), Priority: 2, CreatedAt: ms("2026-09-20"),
			BlockedBy: []string{"report"}, SectionID: ptr("review"), AssigneeID: ptr("me")},
		{ID: "call", Title: "Call the plumber", Labels: []string{"call", "home-office"}, Priority: 3, CreatedAt: ms("2026-10-15"), Evening: true,
			Origin: &api.Origin{Kind: "issue", Provider: "GitHub"}, Sector: ptr("2026-W42")},
		{ID: "paint", Title: "Paint the fence", ProjectID: ptr("home"), ParentID: ptr("garden"), Start: ptr("someday"), CreatedAt: ms("2026-08-01"),
			Origin: &api.Origin{Kind: "url"}, Sector: ptr("2026-09"), SectionID: ptr("gone")},
		{ID: "garden", Title: "Tidy the garden", ProjectID: ptr("home"), Due: &api.Due{Date: "2026-11-02"}, Start: ptr("2026-10-25"),
			Recurrence: ptr("every week"), Habit: true, CreatedAt: ms("2026-07-01"), DayPart: ptr("morning"), AssigneeID: ptr("sam")},
		{ID: "done", Title: "Pay rent", ProjectID: ptr("home"), Due: &api.Due{Date: "2026-10-05"}, CompletedAt: ptr(ms("2026-10-06")), CreatedAt: ms("2026-10-01")},
		{ID: "older", Title: "File taxes", CompletedAt: ptr(ms("2026-09-10")), CreatedAt: ms("2026-08-01"), Labels: []string{"work"}},
		{ID: "skipped", Title: "Tidy the garden", ProjectID: ptr("home"), CompletedAt: ptr(ms("2026-10-10")), Skipped: true, SeriesID: ptr("garden")},
		{ID: "deleted", Title: "Old", DeletedAt: ptr(ms("2026-10-01")), Priority: 1},
		{ID: "archived", Title: "From a closed project", ProjectID: ptr("old"), Priority: 1},
	}
	e := &Env{
		Now: now, WeekStart: time.Monday, MeID: "me", MeNames: []string{"Jo Doe", "jo@example.com"},
		Labels: map[string]api.Label{
			"errand": {ID: "errand", Name: "errand"}, "work": {ID: "work", Name: "Work"}, "call": {ID: "call", Name: "call"},
			"home-office": {ID: "home-office", Name: "home-office"}, "star": {ID: "star", Name: "to*do"},
			"follow": {ID: "follow", Name: "follow up"}, "ex": {ID: "ex", Name: "gone", Deleted: ptr(int64(1))},
		},
		Projects: map[string]api.Project{
			"work": {ID: "work", Name: "Work"}, "client": {ID: "client", Name: "Client A", ParentID: ptr("work"), FlowMode: "sequential"},
			"home": {ID: "home", Name: "Home", FlowMode: "area"}, "old": {ID: "old", Name: "Old", Archived: true},
		},
		Sections: map[string]api.Section{
			"review": {ID: "review", Name: "In review", ProjectID: "client"},
			"gone":   {ID: "gone", Name: "Backlog", ProjectID: "home", Deleted: ptr(int64(1))},
		},
		Tasks: map[string]api.Task{},
	}
	for _, t := range tasks {
		e.Tasks[t.ID] = t
	}
	return e
}

// matching lists the ids of the tasks query lists, sorted.
func matching(t *testing.T, e *Env, query string, completed bool) (string, []string) {
	t.Helper()
	q, err := Parse(query)
	if err != nil {
		t.Fatalf("Parse(%q): %v", query, err)
	}
	m := q.Bind(e)
	var ids []string
	for _, task := range e.Tasks {
		if m.Match(task, completed) {
			ids = append(ids, task.ID)
		}
	}
	slices.Sort(ids)
	return strings.Join(ids, " "), m.Warnings
}

func mustBind(t *testing.T, e *Env, query string) *Matcher {
	t.Helper()
	q, err := Parse(query)
	if err != nil {
		t.Fatalf("Parse(%q): %v", query, err)
	}
	return q.Bind(e)
}

func TestMatch(t *testing.T) {
	e := env()
	const open = "call garden invoice milk paint report"
	for query, want := range map[string]string{
		``:                                  open,
		`open`:                              open,
		`completed`:                         "done older",
		`completed | open`:                  "call done garden invoice milk older paint report",
		`p1`:                                "report",
		`p1 | p2`:                           "invoice report",
		`!p4`:                               "call invoice report",
		`p4 & !someday`:                     "garden milk",
		`@errand`:                           "milk",
		`@WORK`:                             "report",
		`@work & completed`:                 "older",
		`@errand | @call & p1`:              "milk", // & binds tighter than |
		`(@errand | @call) & p3`:            "call",
		`@home*`:                            "call",
		`@*o*`:                              "call report", // home-office, Work, to*do, follow up
		`@to*do`:                            "",            // exactly the label "to*do", which no task has
		`@"follow up" | @call`:              "call",
		`#work`:                             "report",
		`##work`:                            "invoice report",
		`##W*`:                              "invoice report",
		`#"Client A"`:                       "invoice",
		`!#Work & !##Home`:                  "call invoice milk",
		`no project`:                        "call milk",
		`area`:                              "garden paint",
		`!area`:                             "call invoice milk report",
		`AREA & completed`:                  "done",
		`no labels`:                         "garden invoice paint",
		`subtask`:                           "paint",
		`overdue`:                           "invoice",
		`today`:                             "milk",
		`tomorrow`:                          "report",
		`no date`:                           "call paint",
		`no time`:                           "garden invoice milk",
		`no deadline`:                       "call garden invoice milk paint",
		`no start`:                          "call invoice milk report",
		`someday`:                           "paint",
		`deferred`:                          "garden",
		`evening`:                           "call",
		`morning`:                           "garden",
		`afternoon`:                         "",
		`blocked`:                           "invoice",
		`unblocked & overdue`:               "",
		`habit`:                             "garden",
		`recurring & open`:                  "garden",
		`notes`:                             "report",
		`no notes & p1`:                     "",
		`notes: "PERMIT office"`:            "report",
		`notes: report`:                     "",
		`search: report`:                    "report",
		`search: "oat milk" | search:fence`: "milk paint",
		`origin`:                            "call paint",
		`no origin & p1`:                    "report",
		`origin: github`:                    "call",
		`origin: url`:                       "paint",
		`origin: issue`:                     "", // it has a provider, so that is what counts
		`energy`:                            "report",
		`energy: DEEP`:                      "report",
		`energy: low`:                       "",
		`energy: minimal`:                   "",
		`no energy & p2`:                    "invoice",
		`assigned`:                          "garden invoice",
		`unassigned & p1`:                   "report",
		`assigned: me`:                      "invoice",
		`assigned: "jo doe"`:                "invoice",
		`section: "in review"`:              "invoice",
		`section: "In *"`:                   "invoice",
		`no section & ##work`:               "report",
		`no section & #home`:                "garden paint", // its section was deleted
		`sector`:                            "call paint",
		`no sector & p1`:                    "report",
		`sector: this week`:                 "call",
		`sector: 2026-w42`:                  "call",
		`sector: next week`:                 "",
		`carried`:                           "paint",
		// Dates: today is Friday 2026-10-16, and weeks start on Monday.
		`due = today`:                "milk",
		`due <= today`:               "invoice milk",
		`due < today`:                "invoice",
		`due > today`:                "garden report",
		`due >= tomorrow`:            "garden report",
		`due before 2026-10-17`:      "invoice milk",
		`due after 2026-10-17`:       "garden",
		`due = saturday`:             "report",
		`due = friday`:               "milk", // today counts
		`due <= 1 days`:              "invoice milk report",
		`due = 7 days ago`:           "invoice",
		`due = this week`:            "milk report",
		`due = last week`:            "invoice",
		`due < this week`:            "invoice",
		`due <= this week`:           "invoice milk report",
		`due > this week`:            "garden",
		`due = next month`:           "garden",
		`due >= this month`:          "garden invoice milk report",
		`deadline <= 6 days`:         "report",
		`start > today`:              "garden",
		`created > 7 days ago`:       "call milk",
		`created = 1 months ago`:     "invoice",
		`created = 2 months ago`:     "paint",
		`completed = last week`:      "done",
		`completed >= last month`:    "done older",
		`completed < this month`:     "older",
		`completed = 1 week ago`:     "done",
		`completed >= this week`:     "",
		`@work & (completed | open)`: "older report",
		`@nothing | p1`:              "report",
		// Terms otclip can't evaluate list nothing, never a wrong answer.
		`tracked > 1h | p1`: "",
		`!(cost > 100)`:     "",
	} {
		if got, _ := matching(t, e, query, false); got != want {
			t.Errorf("%-34q listed %q, want %q", query, got, want)
		}
	}
	// A view that shows completed tasks lists them, unless the query names a state.
	if got, _ := matching(t, e, `#home`, true); got != "done garden paint" {
		t.Errorf("#home with completed: %q", got)
	}
	if got, _ := matching(t, e, `#home & open`, true); got != "garden paint" {
		t.Errorf("#home & open with completed: %q", got)
	}
	// A name that nothing has matches nothing and is reported, not refused.
	for query, want := range map[string]string{
		`@errands | p1`:       `No label named "errands"`,
		`#nope & @gone`:       `No project named "nope";No label named "gone"`,
		`section: Later`:      `No section named "Later"`,
		`@errands & @errands`: `No label named "errands"`,
		`@errand`:             ``,
	} {
		if _, warn := matching(t, e, query, false); strings.Join(warn, ";") != want {
			t.Errorf("%q warned %q, want %q", query, warn, want)
		}
	}
	// otclip knows no member's name but the account's own. A query that names
	// someone else matches nothing at all, even negated, and says why.
	for _, query := range []string{`assigned: "Sam Lee"`, `!assigned: sam`, `p1 | assigned: sam & assigned: sam`} {
		m := mustBind(t, e, query)
		if strings.Join(m.Unsupported, ";") != "other members by name" {
			t.Errorf("%q: unsupported %q", query, m.Unsupported)
		}
		for _, task := range e.Tasks {
			if m.Match(task, true) {
				t.Errorf("%q matches %q", query, task.ID)
			}
		}
	}
	if m := mustBind(t, e, `assigned: me`); len(m.Unsupported) != 0 {
		t.Errorf("assigned: me is unsupported: %q", m.Unsupported)
	}
	// The week follows its first day: on a Sunday start, this week is Oct 11 to 17.
	e.WeekStart = time.Sunday
	if got, _ := matching(t, e, `due = last week`, false); got != "invoice" {
		t.Errorf("Sunday weeks, last week: %q", got)
	}
	e.WeekStart = time.Saturday // Oct 10 to 16
	if got, _ := matching(t, e, `due = this week`, false); got != "milk" {
		t.Errorf("Saturday weeks, this week: %q", got)
	}
}
