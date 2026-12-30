package quickadd

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local) // Saturday 10:00

var projects = []Name{{ID: "p1", Name: "Family"}, {ID: "p2", Name: "Home Garden"}}
var labels = []Name{{ID: "l1", Name: "phone"}}

func TestParse(t *testing.T) {
	r := Parse("Call mom tomorrow 4pm p1 #Family @phone every week", now, projects, labels)
	if r.Title != "Call mom" {
		t.Errorf("title = %q", r.Title)
	}
	f := r.Fields
	if f.Due == nil || f.Due.Date != "2026-12-06" || f.Due.Time != "16:00" {
		t.Errorf("due = %+v", f.Due)
	}
	if f.Priority == nil || *f.Priority != 1 {
		t.Errorf("priority = %v", f.Priority)
	}
	if f.ProjectID == nil || *f.ProjectID != "p1" {
		t.Errorf("project = %v", f.ProjectID)
	}
	if len(f.Labels) != 1 || f.Labels[0].ID != "l1" {
		t.Errorf("labels = %+v", f.Labels)
	}
	if f.Recurrence == nil || *f.Recurrence != "every week" {
		t.Errorf("recurrence = %v", f.Recurrence)
	}
}

// OpenTodo has no rule for a date: it repeats every year from the due date.
func TestParseEveryDate(t *testing.T) {
	cases := []struct{ in, title, rule, date, time string }{
		{"Test the smoke alarms every 1/1", "Test the smoke alarms", "every year", "2027-01-01", ""},
		{"Test the smoke alarms every 01-01", "Test the smoke alarms", "every year", "2027-01-01", ""},
		{"Test the smoke alarms every jan 1", "Test the smoke alarms", "every year", "2027-01-01", ""},
		{"Test the smoke alarms every 1st January", "Test the smoke alarms", "every year", "2027-01-01", ""},
		{"File taxes 9am every Apr. 15th", "File taxes", "every year", "2027-04-15", "09:00"},
		{"Renew every 12/5", "Renew", "every year", "2026-12-05", ""}, // today counts
		{"Renew every sept 3 for 3 times", "Renew", "every year for 3 times", "2027-09-03", ""},
		{"Renew every 1/1 until 2030-01-01", "Renew", "every year until 2030-01-01", "2027-01-01", ""},
		// The rule's date is the due date; another stays, as a second one.
		{"Renew tomorrow every 1/1", "Renew tomorrow", "every year", "2027-01-01", ""},
		{"Renew 1/1 every year", "Renew", "every year", "2027-01-01", ""},
		// These are no dates: OpenTodo says what is wrong with them.
		{"Renew every 13/45", "Renew", "every 13/45", "", ""},
		{"Renew every feb 30", "Renew", "every feb 30", "", ""},
		// Other rules start on their first date.
		{"Renew every 1st, 15th", "Renew", "every 1st, 15th", "2026-12-15", ""},
		{"Renew every 2 weeks", "Renew", "every 2 weeks", "2026-12-05", ""},
		{"Renew every mon, wed", "Renew", "every monday, wednesday", "2026-12-07", ""},
		{"Renew every last sunday of march", "Renew", "every last sunday of march", "2027-03-28", ""},
	}
	for _, c := range cases {
		r := Parse(c.in, now, projects, labels)
		rule, date, clock := "", "", ""
		if r.Fields.Recurrence != nil {
			rule = *r.Fields.Recurrence
		}
		if r.Fields.Due != nil {
			date, clock = r.Fields.Due.Date, r.Fields.Due.Time
		}
		if r.Title != c.title || rule != c.rule || date != c.date || clock != c.time {
			t.Errorf("Parse(%q) = %q, %q, due %q %q", c.in, r.Title, rule, date, clock)
		}
	}
}

func TestParseKeepsTitleWords(t *testing.T) {
	cases := map[string]string{
		"Review today's notes":          "Review today's notes",
		"Fix bug #123":                  "Fix bug #123", // not a project: stays
		"Sat down with the team on":     "Sat down with the team on",
		"Buy 3 apples":                  "Buy 3 apples",
		"Water the #home-garden plants": "Water the plants",
	}
	for in, want := range cases {
		if r := Parse(in, now, projects, labels); r.Title != want {
			t.Errorf("Parse(%q).Title = %q, want %q", in, r.Title, want)
		}
	}
}

func TestParseDateAndTime(t *testing.T) {
	cases := []struct{ in, date, time string }{
		{"Dentist on fri at 2:30pm", "2026-12-11", "14:30"},
		{"Standup 09:15", "2026-12-06", "09:15"}, // already past today → tomorrow
		{"Lunch 12pm", "2026-12-05", "12:00"},
		{"Pay rent 12-31", "2026-12-31", ""},
		{"Plan next mon", "2026-12-07", ""},
		{"Later +2w", "2026-12-19", ""},
	}
	for _, c := range cases {
		r := Parse(c.in, now, projects, labels)
		if r.Fields.Due == nil || r.Fields.Due.Date != c.date || r.Fields.Due.Time != c.time {
			t.Errorf("Parse(%q).Due = %+v, want %s %s", c.in, r.Fields.Due, c.date, c.time)
		}
	}
	if r := Parse("tomorrow", now, nil, nil); r.Title != "tomorrow" || r.Fields.Due != nil {
		t.Errorf("a lone date word is the title: %+v", r)
	}
}

func TestParseNewLabel(t *testing.T) {
	r := Parse("Pick up parcel @errands", now, projects, labels)
	if len(r.Fields.Labels) != 1 || r.Fields.Labels[0].ID != "" || r.Fields.Labels[0].Name != "errands" {
		t.Errorf("labels = %+v", r.Fields.Labels)
	}
}

func TestParseEnergy(t *testing.T) {
	for in, want := range map[string]string{
		"Draft the proposal ~deep":       "deep",
		"~Low Tidy the desk tomorrow":    "low",
		"Reply to Sam ~medium p2 @phone": "medium",
	} {
		r := Parse(in, now, projects, labels)
		if r.Fields.Energy == nil || *r.Fields.Energy != want {
			t.Errorf("Parse(%q).Energy = %v, want %s", in, r.Fields.Energy, want)
		}
		if got := r.Title; got != "Draft the proposal" && got != "Tidy the desk" && got != "Reply to Sam" {
			t.Errorf("Parse(%q).Title = %q", in, got)
		}
	}
	// Anything else after ~ stays in the title.
	for _, in := range []string{"Run ~5km", "Ask about ~deeper pools", "Costs ~ 20"} {
		if r := Parse(in, now, projects, labels); r.Fields.Energy != nil || r.Title != in {
			t.Errorf("Parse(%q) = %q with energy %v", in, r.Title, r.Fields.Energy)
		}
	}
}

func TestParseEstimate(t *testing.T) {
	for in, want := range map[string]int{
		"Write the report +30m":         30,
		"Write the report +45min p2":    45,
		"+2h Write the report tomorrow": 120,
		"Write the report +1h30":        90,
		"Write the report +1.5h @phone": 90,
	} {
		r := Parse(in, now, projects, labels)
		if r.Fields.Estimate == nil || *r.Fields.Estimate != want {
			t.Errorf("Parse(%q).Estimate = %v, want %d", in, r.Fields.Estimate, want)
		}
		if r.Title != "Write the report" {
			t.Errorf("Parse(%q).Title = %q", in, r.Title)
		}
	}
	// A date keeps its meaning, and so does anything that isn't a length.
	r := Parse("Later +2w", now, projects, labels)
	if r.Fields.Estimate != nil || r.Fields.Due == nil || r.Fields.Due.Date != "2026-12-19" {
		t.Errorf("+2w: estimate %v, due %+v", r.Fields.Estimate, r.Fields.Due)
	}
	// "+2" alone is two minutes, as in OpenTodo; "+2 hours" is not a length.
	for _, in := range []string{"Add +30mg of salt", "Score was 2 hours ago", "Too long +200h"} {
		if r := Parse(in, now, projects, labels); r.Fields.Estimate != nil || r.Title != in {
			t.Errorf("Parse(%q) = %q with estimate %v", in, r.Title, r.Fields.Estimate)
		}
	}
}

func TestParseDeadline(t *testing.T) {
	cases := []struct{ in, title, deadline, due, time string }{
		{"Install winter tires by 12-31", "Install winter tires", "2026-12-31", "", ""},
		{"Send report deadline friday", "Send report", "2026-12-11", "", ""},
		{"Pay tax tomorrow by fri", "Pay tax", "2026-12-11", "2026-12-06", ""},
		{"Plan the party 4pm by next mon p2", "Plan the party", "2026-12-07", "2026-12-05", "16:00"},
		{"File the claim 9am by today", "File the claim", "2026-12-05", "2026-12-05", "09:00"},
		// A deadline has no time: with one, by is part of the due date.
		{"Pay tax by friday 5pm", "Pay tax", "", "2026-12-11", "17:00"},
		{"Call back by 5pm", "Call back", "", "2026-12-05", "17:00"},
		// Without a date after it, the word is just text.
		{"Review deadline policy", "Review deadline policy", "", "", ""},
		{"Stand by", "Stand by", "", "", ""},
		{"by friday", "by", "", "2026-12-11", ""},
	}
	for _, c := range cases {
		r := Parse(c.in, now, projects, labels)
		deadline, due, clock := "", "", ""
		if r.Fields.Deadline != nil {
			deadline = *r.Fields.Deadline
		}
		if r.Fields.Due != nil {
			due, clock = r.Fields.Due.Date, r.Fields.Due.Time
		}
		if r.Title != c.title || deadline != c.deadline || due != c.due || clock != c.time {
			t.Errorf("Parse(%q) = %q, deadline %q, due %q %q; want %q, %q, %q %q",
				c.in, r.Title, deadline, due, clock, c.title, c.deadline, c.due, c.time)
		}
	}
	r := Parse("Pay tax tomorrow by fri", now, projects, labels)
	if len(r.Chips) != 2 || r.Chips[0].Kind != "due" || r.Chips[1].Kind != "deadline" || r.Chips[1].Text != "by Fri Dec 11" {
		t.Errorf("chips = %+v", r.Chips)
	}
}

func TestParseEvening(t *testing.T) {
	cases := []struct{ in, title, date, time string }{
		{"Read chapter 3 tonight", "Read chapter 3", "2026-12-05", ""},
		{"Call Ana tonight at 8pm", "Call Ana", "2026-12-05", "20:00"},
		{"Call Ana this evening 9am", "Call Ana", "2026-12-05", "09:00"}, // passed, but still today
		{"Movie night fri this evening", "Movie night", "2026-12-11", ""},
		{"This evening tidy up p2", "tidy up", "2026-12-05", ""},
	}
	for _, c := range cases {
		r := Parse(c.in, now, projects, labels)
		if r.Title != c.title || r.Fields.Evening == nil || !*r.Fields.Evening || r.Fields.Due == nil ||
			r.Fields.Due.Date != c.date || r.Fields.Due.Time != c.time {
			t.Errorf("Parse(%q) = %q, evening %v, due %+v; want %q on %s %s", c.in, r.Title, r.Fields.Evening, r.Fields.Due, c.title, c.date, c.time)
		}
	}
	// Anything else stays in the title.
	for _, in := range []string{"Prepare this evenings talk", "Evening walk", "Plan this"} {
		if r := Parse(in, now, projects, labels); r.Fields.Evening != nil || r.Title != in {
			t.Errorf("Parse(%q) = %q, evening %v", in, r.Title, r.Fields.Evening)
		}
	}
}

func TestParseSymbolsLikeOpenTodo(t *testing.T) {
	projects := []Name{
		{ID: "p1", Name: "Family"},
		{ID: "p2", Name: "Home Garden"},
		{ID: "p3", Name: "Home"},
		{ID: "p4", Name: "Docs", ParentID: "p3"},
		{ID: "p5", Name: "Docs", ParentID: "p1"},
		{ID: "p6", Name: "Travel"},
	}
	cases := []struct {
		in, title, project string
	}{
		{"Pack #trav", "Pack", "p6"},        // a unique prefix
		{"Weed #homegarden", "Weed", "p2"},  // spaces ignored
		{"Rake #Home", "Rake", "p3"},        // the exact name wins over the prefix
		{"Fix #ho", "Fix #ho", ""},          // a prefix of two projects stays
		{"Scan #Home/Docs", "Scan", "p4"},   // a sub-project by path
		{"Scan #family/docs", "Scan", "p5"}, // any case
		{"Scan #Travel/Docs", "Scan #Travel/Docs", ""},
		{"Plan #trav #family", "Plan #family", "p6"}, // the first project counts
	}
	for _, c := range cases {
		r := Parse(c.in, now, projects, labels)
		got := ""
		if r.Fields.ProjectID != nil {
			got = *r.Fields.ProjectID
		}
		if r.Title != c.title || got != c.project {
			t.Errorf("Parse(%q) = %q in %q, want %q in %q", c.in, r.Title, got, c.title, c.project)
		}
	}
}

func TestParseEnergyPrefixes(t *testing.T) {
	cases := map[string]string{"~d": "deep", "~me": "medium", "~L": "low", "~deep,": "deep", "~m": "medium"}
	for in, want := range cases {
		r := Parse("Draft "+in, now, nil, nil)
		if r.Fields.Energy == nil || *r.Fields.Energy != want || r.Title != "Draft" {
			t.Errorf("Parse(%q): energy %v, title %q", in, r.Fields.Energy, r.Title)
		}
	}
	if r := Parse("Dinner for ~6 people", now, nil, nil); r.Fields.Energy != nil || r.Title != "Dinner for ~6 people" {
		t.Errorf("~6: energy %v, title %q", r.Fields.Energy, r.Title)
	}
	if r := Parse("Draft ~low ~deep", now, nil, nil); *r.Fields.Energy != "deep" {
		t.Errorf("the last energy counts, got %v", *r.Fields.Energy)
	}
}

func TestParseEstimatesLikeOpenTodo(t *testing.T) {
	cases := map[string]int{"+30": 30, "+30m": 30, "+45min": 45, "+2h": 120, "+1h30": 90, "+1.5h": 90, "45min": 45, "2h": 120, "+2h,": 120}
	for in, want := range cases {
		r := Parse("Write "+in, now, nil, nil)
		if r.Fields.Estimate == nil || *r.Fields.Estimate != want || r.Title != "Write" {
			t.Errorf("Parse(%q): estimate %v, title %q", in, r.Fields.Estimate, r.Title)
		}
	}
	for _, in := range []string{"Write 30m", "Write 1h30", "Write +0", "Write +10081"} {
		if r := Parse(in, now, nil, nil); r.Fields.Estimate != nil {
			t.Errorf("Parse(%q): estimate %d, want none", in, *r.Fields.Estimate)
		}
	}
	if r := Parse("Later +3d", now, nil, nil); r.Fields.Estimate != nil || r.Fields.Due == nil || r.Fields.Due.Date != "2026-12-08" {
		t.Errorf("+3d is a date: %+v", r.Fields)
	}
}

func TestParseQuotesKeepWords(t *testing.T) {
	r := Parse(`Watch "Next Friday" tomorrow`, now, projects, labels)
	if r.Title != "Watch Next Friday" || r.Fields.Due == nil || r.Fields.Due.Date != "2026-12-06" {
		t.Errorf("title %q, due %+v", r.Title, r.Fields.Due)
	}
	r = Parse(`Email "#Family @phone p1"`, now, projects, labels)
	if r.Title != "Email #Family @phone p1" || r.Fields.ProjectID != nil || r.Fields.Labels != nil || r.Fields.Priority != nil {
		t.Errorf("quoted tokens were read: %q %+v", r.Title, r.Fields)
	}
	r = Parse(`Buy 2" nails p2`, now, projects, labels)
	if r.Title != `Buy 2" nails` || r.Fields.Priority == nil {
		t.Errorf("an unpaired quote: %q %+v", r.Title, r.Fields)
	}
}

func TestParseTrailingCommas(t *testing.T) {
	r := Parse("Call Ana p2, @phone,", now, projects, labels)
	if r.Title != "Call Ana" || r.Fields.Priority == nil || *r.Fields.Priority != 2 || len(r.Fields.Labels) != 1 || r.Fields.Labels[0].ID != "l1" {
		t.Errorf("title %q, fields %+v", r.Title, r.Fields)
	}
	r = Parse("Call p1 p3", now, projects, labels)
	if r.Title != "Call p3" || *r.Fields.Priority != 1 {
		t.Errorf("the first priority counts: %q %d", r.Title, *r.Fields.Priority)
	}
}
