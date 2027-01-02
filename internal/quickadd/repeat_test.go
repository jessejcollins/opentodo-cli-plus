package quickadd

import (
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// show writes what a line was read as: "title | rule | date time".
func show(r Result) string {
	rule := ""
	if r.Fields.Recurrence != nil {
		rule = *r.Fields.Recurrence
	}
	due := api.Due{}
	if r.Fields.Due != nil {
		due = *r.Fields.Due
	}
	return r.Title + " | " + rule + " | " + strings.TrimSpace(due.Date+" "+due.Time)
}

// Only the words of the rule are the rule: a time after it is the due time,
// and the task is due on the rule's first date.
func TestParseRuleAndTime(t *testing.T) { // now is Saturday, Dec 5, 10:00
	for in, want := range map[string]string{
		"Staff meeting every wednesday 8am":     "Staff meeting | every wednesday | 2026-12-09 08:00",
		"Staff meeting every wednesday at 8am":  "Staff meeting | every wednesday | 2026-12-09 08:00",
		"Staff meeting every WED, 8am":          "Staff meeting | every wednesday | 2026-12-09 08:00",
		"Staff meeting 8am every wednesday":     "Staff meeting | every wednesday | 2026-12-09 08:00",
		"Staff meeting at 8am every wednesday":  "Staff meeting | every wednesday | 2026-12-09 08:00",
		"Staff meeting every wednesday":         "Staff meeting | every wednesday | 2026-12-09",
		"Staff meeting every wednesday 16:30":   "Staff meeting | every wednesday | 2026-12-09 16:30",
		"Stretch every day 9am":                 "Stretch | every day | 2026-12-06 09:00", // passed today
		"Stretch every day 11am":                "Stretch | every day | 2026-12-05 11:00",
		"Stretch every saturday 9am":            "Stretch | every saturday | 2026-12-12 09:00",
		"Stretch every saturday 11am":           "Stretch | every saturday | 2026-12-05 11:00",
		"Stretch every saturday":                "Stretch | every saturday | 2026-12-05",
		"Stretch every weekday 7am":             "Stretch | every weekday | 2026-12-07 07:00",
		"Stand by every day 11am":               "Stand by | every day | 2026-12-05 11:00",
		"Read every book every friday 8pm":      "Read every book | every friday | 2026-12-11 20:00",
		"Renew every 1/1 9am":                   "Renew | every year | 2027-01-01 09:00",
		"Renew every 12/5 9am":                  "Renew | every year | 2027-12-05 09:00", // passed today
		"Review every 2 weeks on friday 3pm":    "Review | every 2 weeks on friday | 2026-12-11 15:00",
		"Review every month on the 15th at 3pm": "Review | every 15th | 2026-12-15 15:00",
		"Review every 3 days after completion 11am": "Review | every 3 days after completion | " +
			"2026-12-05 11:00",
		// A typed date wins, before or after the rule.
		"Staff meeting 12/16 every wednesday 8am": "Staff meeting | every wednesday | 2026-12-16 08:00",
		"Staff meeting tomorrow every wednesday":  "Staff meeting | every wednesday | 2026-12-06",
		"Staff meeting every wednesday 8am 12/16": "Staff meeting | every wednesday | 2026-12-16 08:00",
		// A second day is a date, unless a comma or "and" makes it a list.
		"Staff meeting every wednesday sat 8am":  "Staff meeting | every wednesday | 2026-12-12 08:00",
		"Staff meeting every wednesday, sat 8am": "Staff meeting | every wednesday, saturday | 2026-12-09 08:00",
		"Staff meeting every wednesday, 8am":     "Staff meeting | every wednesday | 2026-12-09 08:00",
		// The rule's ending is a part of it.
		"Class every monday for 3 times 8am":        "Class | every monday for 3 times | 2026-12-07 08:00",
		"Class every monday until 2027-01-31 8am":   "Class | every monday until 2027-01-31 | 2026-12-07 08:00",
		"Class every monday until dec 31 8am":       "Class | every monday until 2026-12-31 | 2026-12-07 08:00",
		"Class every monday until 1/31 at 8am":      "Class | every monday until 2027-01-31 | 2026-12-07 08:00",
		"Class every monday until jan 31 2028":      "Class | every monday until 2028-01-31 | 2026-12-07",
		"Class every day until friday":              "Class | every day until 2026-12-11 | 2026-12-05",
		"Class every monday until the holidays":     "Class | every monday until the holidays | ",
		"Class every monday until 2027-02-30":       "Class | every monday until 2027-02-30 | ",
		"Class every monday for 3 weeks":            "Class for 3 weeks | every monday | 2026-12-07",
		"Class every monday, wednesday and fri 8am": "Class | every monday, wednesday, friday | 2026-12-07 08:00",
		"Class every wed, mon 8am":                  "Class | every monday, wednesday | 2026-12-07 08:00",
		"Class every 1st and 15th 8am":              "Class | every 1st, 15th | 2026-12-15 08:00",
		"Class every 2nd tuesday 8am":               "Class | every 2nd tuesday | 2026-12-08 08:00",
		"Class every first weekday of the month":    "Class | every 1st weekday | 2027-01-01",
		"Class every last day of the month 8am":     "Class | every last day | 2026-12-31 08:00",
		"Class every last friday 8am":               "Class | every last friday | 2026-12-25 08:00",
		"Class every 31st 8am":                      "Class | every 31st | 2026-12-31 08:00",
		// A number before a unit is an interval, and before "of the month" a day.
		"Class every 2nd week":                      "Class | every 2 weeks | 2026-12-05",
		"Class every 3rd day 8am":                   "Class | every 3 days | 2026-12-06 08:00",
		"Class every 2nd months":                    "Class | every 2 months | 2026-12-05",
		"Class every 10th year":                     "Class | every 10 years | 2026-12-05",
		"Class every 2nd week on monday 8am":        "Class | every 2 weeks on monday | 2026-12-07 08:00",
		"Class every 2nd month on the first sunday": "Class | every 2 months on the 1st sunday | 2026-12-06",
		"Class every 2nd week after completion":     "Class | every 2 weeks after completion | 2026-12-05",
		"Class every 2nd week for 3 times":          "Class | every 2 weeks for 3 times | 2026-12-05",
		"Class every 2nd week until 12/31":          "Class | every 2 weeks until 2026-12-31 | 2026-12-05",
		"Class every 2nd day of the month 8am":      "Class | every 2nd | 2027-01-02 08:00",
		"Class every 1st day of the month":          "Class | every 1st | 2027-01-01",
		"Class every 2nd and 4th day of the month":  "Class | every 2nd, 4th | 2027-01-02",
		"Class every 2nd":                           "Class | every 2nd | 2027-01-02",
		"Class every 2nd, week plan":                "Class week plan | every 2nd | 2027-01-02",
		// No rule of OpenTodo's: the server says so.
		"Class every 2nd week of the month": "Class | every 2nd week of the month | ",
		"Class every 2nd and 4th week":      "Class | every 2nd and 4th week | ",
		"Class every 2 mondays 8am":         "Class | every 2 mondays 8am | ",
		"Class every 5th friday 8am":        "Class | every 5th friday 8am | ",
		"Class every full moon 8am p1":      "Class | every full moon 8am p1 | ",
	} {
		if got := show(Parse(in, now, projects, labels)); got != want {
			t.Errorf("Parse(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// What follows the rule is read as anywhere else on the line.
func TestParseTokensAfterRule(t *testing.T) {
	r := Parse("Staff meeting every wednesday 8am #Family +15m @phone ~low p2 by fri", now, projects, labels)
	if got := show(r); got != "Staff meeting | every wednesday | 2026-12-09 08:00" {
		t.Error(got)
	}
	f := r.Fields
	if f.ProjectID == nil || *f.ProjectID != "p1" || f.Estimate == nil || *f.Estimate != 15 || len(f.Labels) != 1 ||
		f.Energy == nil || *f.Energy != "low" || f.Priority == nil || *f.Priority != 2 ||
		f.Deadline == nil || *f.Deadline != "2026-12-11" {
		t.Errorf("fields %+v", f)
	}
	var chips []string
	for _, c := range r.Chips {
		chips = append(chips, c.Kind+"="+c.Text)
	}
	if s := strings.Join(chips, " "); !strings.Contains(s, "recurrence=every wednesday ") || !strings.Contains(s, "08:00") {
		t.Errorf("chips %q", s)
	}

	// RuleDate tells the rule's first date from a typed one.
	for in, want := range map[string]bool{
		"Staff meeting every wednesday 8am":       true,
		"Staff meeting every wednesday":           true,
		"Staff meeting every wednesday 8am 12/16": false,
		"Staff meeting every 1/1":                 false,
		"Staff meeting every full moon":           false,
		"Staff meeting 8am":                       false,
	} {
		if got := Parse(in, now, projects, labels).RuleDate; got != want {
			t.Errorf("Parse(%q).RuleDate = %v", in, got)
		}
	}
}

func TestFirstDate(t *testing.T) {
	for _, c := range []struct{ rule, from, want string }{
		{"every friday", "2026-12-04", "2026-12-04"},
		{"every friday", "2026-12-05", "2026-12-11"},
		{"every 3 days", "2026-12-05", "2026-12-05"},
		{"every full moon", "2026-12-05", "2026-12-05"},
		{"every 31st", "2027-02-01", "2027-02-28"}, // the last day of a shorter month
		{"every 15th", "2026-12-16", "2027-01-15"},
		{"every 4th thursday", "2026-12-01", "2026-12-24"},
		{"every last weekday", "2027-01-01", "2027-01-29"},
		{"every 1st weekday", "2027-08-01", "2027-08-02"},
		{"every last sunday of march", "2027-03-29", "2028-03-26"},
		{"every monday, wednesday for 3 times", "2026-12-08", "2026-12-09"},
	} {
		from, err := time.Parse(time.DateOnly, c.from)
		if err != nil {
			t.Fatal(err)
		}
		if got := FirstDate(c.rule, from); got != c.want {
			t.Errorf("FirstDate(%q, %s) = %s, want %s", c.rule, c.from, got, c.want)
		}
	}
}
