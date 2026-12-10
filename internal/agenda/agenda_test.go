package agenda

import (
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Saturday, 5 December 2026.
var today = time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local)

func ptr[T any](v T) *T { return &v }

func task(id, due string, f func(*api.Task)) api.Task {
	t := api.Task{ID: id, Title: id, Priority: 4}
	if due != "" {
		t.Due = &api.Due{Date: due}
	}
	if f != nil {
		f(&t)
	}
	return t
}

func ids(g Group) []string {
	var out []string
	for _, t := range g.Tasks {
		out = append(out, t.ID)
	}
	return out
}

func TestToday(t *testing.T) {
	tasks := []api.Task{
		task("old", "2026-12-01", nil),
		task("yesterday", "2026-12-04", nil),
		task("plain", "2026-12-05", nil),
		task("urgent", "2026-12-05", func(t *api.Task) { t.Priority = 1 }),
		task("timed", "2026-12-05", func(t *api.Task) { t.Due.Time = "08:00" }),
		task("evening", "2026-12-05", func(t *api.Task) { t.Evening = true }),
		task("deadline", "", func(t *api.Task) { t.Deadline = ptr("2026-12-05") }),
		task("done", "2026-12-05", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
		task("deleted", "2026-12-05", func(t *api.Task) { t.DeletedAt = ptr(int64(1)) }),
		task("tomorrow", "2026-12-06", nil),
		task("undated", "", nil),
	}
	gs := Today(tasks, today, nil)
	if len(gs) != 3 {
		t.Fatalf("got %d groups, want overdue, today, evening", len(gs))
	}
	check := func(g Group, key string, want ...string) {
		t.Helper()
		got := ids(g)
		if g.Key != key || len(got) != len(want) {
			t.Fatalf("group %s = %v, want %s %v", g.Key, got, key, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("group %s = %v, want %v", key, got, want)
			}
		}
	}
	check(gs[0], "overdue", "old", "yesterday")
	check(gs[1], "2026-12-05", "timed", "urgent", "deadline", "plain")
	check(gs[2], "evening", "evening")
}

func TestTodayFocusComesFirst(t *testing.T) {
	tasks := []api.Task{
		task("old", "2026-12-01", nil),
		task("plain", "2026-12-05", nil),
		task("later", "2026-12-20", nil),
		task("undated", "", nil),
		task("done", "2026-12-05", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
	}
	// Stored order is kept; a task of another day or none can be in focus; a
	// completed, unknown or repeated id is left out.
	gs := Today(tasks, today, []string{"later", "done", "nope", "old", "undated", "later"})
	if len(gs) != 2 || gs[0].Key != FocusKey || gs[0].Title != "Today’s focus" {
		t.Fatalf("got %+v", gs)
	}
	if got := ids(gs[0]); len(got) != 3 || got[0] != "later" || got[1] != "old" || got[2] != "undated" {
		t.Fatalf("focus = %v", got)
	}
	// Listed once: "old" leaves Overdue, which is then empty and not shown.
	if gs[1].Key != "2026-12-05" || len(gs[1].Tasks) != 1 {
		t.Fatalf("today group = %+v", gs[1])
	}
}

func TestUpcomingFocusComesFirst(t *testing.T) {
	tasks := []api.Task{
		task("today", "2026-12-05", nil),
		task("tomorrow", "2026-12-06", nil),
		task("later", "2026-12-12", nil),
	}
	gs := Upcoming(tasks, today, 14, []string{"later", "today"})
	if len(gs) != 2 || gs[0].Key != FocusKey {
		t.Fatalf("got %+v", gs)
	}
	if got := ids(gs[0]); len(got) != 2 || got[0] != "later" || got[1] != "today" {
		t.Fatalf("focus = %v", got)
	}
	// "later" is listed only in the focus, so its day has no group.
	if gs[1].Key != "2026-12-06" || len(gs[1].Tasks) != 1 {
		t.Fatalf("day groups = %+v", gs[1:])
	}
}

func TestTodayAlwaysHasTodayGroup(t *testing.T) {
	gs := Today(nil, today, nil)
	if len(gs) != 1 || gs[0].Title != "Today · Sat Dec 5" {
		t.Fatalf("got %+v", gs)
	}
}

func TestUpcoming(t *testing.T) {
	tasks := []api.Task{
		task("today", "2026-12-05", nil),
		task("tomorrow", "2026-12-06", nil),
		task("later", "2026-12-12", nil),
		task("edge", "2026-12-19", nil),
		task("too-far", "2026-12-20", nil),
		task("tomorrow-p1", "2026-12-06", func(t *api.Task) { t.Priority = 1 }),
	}
	gs := Upcoming(tasks, today, 14, nil)
	if len(gs) != 3 {
		t.Fatalf("got %d groups: %+v", len(gs), gs)
	}
	if gs[0].Title != "Tomorrow · Sun Dec 6" || ids(gs[0])[0] != "tomorrow-p1" {
		t.Errorf("first group = %q %v", gs[0].Title, ids(gs[0]))
	}
	if gs[2].Key != "2026-12-19" {
		t.Errorf("last group = %s", gs[2].Key)
	}
}

func TestParseDate(t *testing.T) {
	cases := map[string]string{
		"today":      "2026-12-05",
		"tomorrow":   "2026-12-06",
		"tom":        "2026-12-06",
		"+3":         "2026-12-08",
		"3":          "2026-12-08",
		"+2w":        "2026-12-19",
		"mon":        "2026-12-07",
		"Monday":     "2026-12-07",
		"sat":        "2026-12-12", // never today
		"next fri":   "2026-12-11",
		"2027-01-15": "2027-01-15",
		"12-24":      "2026-12-24",
		"1/3":        "2027-01-03", // already past this year
	}
	for in, want := range cases {
		if got, ok := ParseDate(in, today); !ok || got != want {
			t.Errorf("ParseDate(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "t", "s", "someday", "next week", "2026-02-30"} {
		if got, ok := ParseDate(in, today); ok {
			t.Errorf("ParseDate(%q) = %q, want no match", in, got)
		}
	}
}

func TestSearch(t *testing.T) {
	tasks := []api.Task{
		task("Buy oat milk", "2026-12-08", nil),
		task("buy MILK", "", nil),
		task("Milk the goat, then buy feed", "2026-12-01", nil),
		task("Buy bread", "2026-12-05", nil),
		task("Buy milk (done)", "2026-12-05", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
		task("Buy milk (deleted)", "2026-12-05", func(t *api.Task) { t.DeletedAt = ptr(int64(1)) }),
	}
	g := Search(tasks, nil, nil, today, "  milk BUY ")
	if g.Key != SearchKey || g.Title != "Tasks matching “milk BUY”" {
		t.Fatalf("group %q %q", g.Key, g.Title)
	}
	// Every word, any order and case; open tasks only; dated by date, then undated.
	got := ids(g)
	want := []string{"Milk the goat, then buy feed", "Buy oat milk", "buy MILK"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	// Word starts rank first: "b" finds "about" too, but after "Buy" and "bread".
	ranked := Search([]api.Task{
		task("Email about the offsite", "2026-12-01", nil),
		task("Buy bread", "2026-12-09", nil),
		task("Plan: book flights", "", nil),
	}, nil, nil, today, "b")
	if got := ids(ranked); len(got) != 3 || got[0] != "Buy bread" || got[1] != "Plan: book flights" || got[2] != "Email about the offsite" {
		t.Fatalf("ranking = %v", got)
	}
	if g := Search(tasks, nil, nil, today, "   "); len(g.Tasks) != 0 {
		t.Fatalf("an empty query matched %v", ids(g))
	}
}

func child(id, parent, due string, f func(*api.Task)) api.Task {
	return task(id, due, func(t *api.Task) {
		t.ParentID = ptr(parent)
		if f != nil {
			f(t)
		}
	})
}

func TestNest(t *testing.T) {
	tasks := []api.Task{
		task("a", "", nil),
		child("a2", "a", "", nil),
		child("b1", "b", "", nil), // parent listed after it
		task("b", "", nil),
		child("a1", "a", "", nil),
		child("a1x", "a1", "", nil),
		child("orphan", "elsewhere", "", nil),
		child("loop1", "loop2", "", nil),
		child("loop2", "loop1", "", nil),
	}
	got, depth := Nest(tasks)
	want := []string{"a", "a2", "a1", "a1x", "b", "b1", "orphan", "loop1", "loop2"}
	wantDepth := []int{0, 1, 1, 2, 0, 1, 0, 0, 1}
	if len(got) != len(want) {
		t.Fatalf("got %d tasks", len(got))
	}
	for i := range want {
		if got[i].ID != want[i] || depth[i] != wantDepth[i] {
			t.Fatalf("at %d: %s depth %d; want %s depth %d", i, got[i].ID, depth[i], want[i], wantDepth[i])
		}
	}
}

func TestProgressAndChildren(t *testing.T) {
	done := func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }
	tasks := []api.Task{
		task("p", "", nil),
		child("c3", "p", "", func(t *api.Task) { t.Position = 3 }),
		child("c1", "p", "", func(t *api.Task) { done(t); t.Position = 1 }),
		child("c2", "p", "", func(t *api.Task) { t.Position = 2 }),
		child("gone", "p", "", func(t *api.Task) { t.DeletedAt = ptr(int64(1)) }),
		child("g", "c2", "", nil),
	}
	pr := ProgressOf(tasks)
	if pr["p"] != (Progress{Done: 1, Total: 3}) || pr["c2"] != (Progress{Total: 1}) {
		t.Fatalf("progress = %+v", pr)
	}
	if _, ok := pr["c3"]; ok {
		t.Error("a task without subtasks has progress")
	}
	kids := Children(tasks, "p")
	if len(kids) != 3 || kids[0].ID != "c2" || kids[1].ID != "c3" || kids[2].ID != "c1" {
		t.Fatalf("children = %v", kids)
	}
}

func TestWithoutKept(t *testing.T) {
	done := func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }
	tasks := []api.Task{
		task("done", "2026-12-05", done),
		child("kept", "done", "2026-12-05", nil),
		child("kept-deep", "kept", "2026-12-05", nil),
		child("finished", "done", "2026-12-05", done),
		task("deleted", "", func(t *api.Task) { t.DeletedAt = ptr(int64(1)); done(t) }),
		child("free", "deleted", "2026-12-05", nil), // a deleted parent ends the walk
		child("missing", "nowhere", "2026-12-05", nil),
		task("open", "", nil),
		child("listed", "open", "2026-12-05", nil),
	}
	var got []string
	for _, x := range WithoutKept(tasks) {
		got = append(got, x.ID)
	}
	want := "done finished deleted free missing open listed"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestShiftDate(t *testing.T) {
	for _, c := range []struct{ date, from, to, want string }{
		{"2026-12-06", "2026-12-05", "2026-12-07", "2026-12-08"},
		{"2026-12-06", "2026-12-05", "2026-12-01", "2026-12-02"},
		{"2027-01-01", "2026-03-28", "2026-03-30", "2027-01-03"}, // across a DST change
		{"bad", "2026-12-05", "2026-12-07", "bad"},
	} {
		if got := ShiftDate(c.date, c.from, c.to); got != c.want {
			t.Errorf("ShiftDate(%s, %s, %s) = %s, want %s", c.date, c.from, c.to, got, c.want)
		}
	}
}

func TestSeriesDateTaken(t *testing.T) {
	s := func(v string) *string { return &v }
	done := int64(1)
	series := api.Task{ID: "s", Recurrence: s("every day"), Due: &api.Due{Date: "2026-12-05"}}
	tasks := []api.Task{
		series,
		{ID: "a", SeriesID: s("s"), OccurrenceDate: s("2026-12-01"), CompletedAt: &done},
		{ID: "b", SeriesID: s("s"), OccurrenceDate: s("2026-12-02"), CompletedAt: &done, Skipped: true},
		{ID: "c", SeriesID: s("s"), OccurrenceDate: s("2026-12-03"), Due: &api.Due{Date: "2026-12-09"}},
		{ID: "d", SeriesID: s("s"), OccurrenceDate: s("2026-12-04"), DeletedAt: &done},
		{ID: "e", SeriesID: s("other"), OccurrenceDate: s("2026-12-06"), CompletedAt: &done},
	}
	for date, want := range map[string]string{
		"2026-12-01": "done", "2026-12-02": "skipped", "2026-12-03": "moved",
		"2026-12-04": "", "2026-12-06": "", "2026-12-09": "",
	} {
		if got := SeriesDateTaken(tasks, series, date); got != want {
			t.Errorf("%s: %q, want %q", date, got, want)
		}
	}
	after := series
	after.Recurrence = s("every 3 days after completion")
	if got := SeriesDateTaken(tasks, after, "2026-12-01"); got != "" {
		t.Errorf("a completion-relative rule has no taken dates: %q", got)
	}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string]string{
		"4pm": "16:00", "4:30PM": "16:30", "12pm": "12:00", "12am": "00:00", "16:00": "16:00", "9:05": "09:05",
		"4": "", "13pm": "", "24:00": "", "9:60": "", "12-24": "", "noon": "",
	} {
		if got, ok := ParseClock(in); got != want || ok != (want != "") {
			t.Errorf("ParseClock(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestParseWhen(t *testing.T) {
	today := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) // a Wednesday
	for in, want := range map[string]When{
		"tomorrow":            {Date: "2026-12-03"},
		"tomorrow 12pm":       {Date: "2026-12-03", Time: "12:00"},
		"Tomorrow Noon":       {Date: "2026-12-03", Time: "12:00"},
		"noon tomorrow":       {Date: "2026-12-03", Time: "12:00"},
		"tomorrow at 4:30pm":  {Date: "2026-12-03", Time: "16:30"},
		"fri 9 am":            {Date: "2026-12-04", Time: "09:00"},
		"on next fri @ 16:00": {Date: "2026-12-04", Time: "16:00"},
		"+3 midnight":         {Date: "2026-12-05", Time: "00:00"},
		"12-24 midday":        {Date: "2026-12-24", Time: "12:00"},
		"3":                   {Date: "2026-12-05"}, // three days, not three o'clock
		"3pm":                 {Time: "15:00"},
		"at 15:00":            {Time: "15:00"},
		"no time":             {NoTime: true},
		"tomorrow all day":    {Date: "2026-12-03", NoTime: true},
		"fri anytime":         {Date: "2026-12-04", NoTime: true},
		"next week 3pm":       {Time: "15:00", Rest: "next week"},
		"in 2 weeks":          {Rest: "in 2 weeks"},
	} {
		if got, ok := ParseWhen(in, today); !ok || got != want {
			t.Errorf("ParseWhen(%q) = %+v, %v; want %+v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "  ", "at"} {
		if got, ok := ParseWhen(in, today); ok {
			t.Errorf("ParseWhen(%q) = %+v, want nothing", in, got)
		}
	}
}

func TestSearchByLabel(t *testing.T) {
	labels := map[string]api.Label{
		"l1": {ID: "l1", Name: "errands"},
		"l2": {ID: "l2", Name: "Waiting for"},
		"l3": {ID: "l3", Name: "wait"},
	}
	with := func(l ...string) func(*api.Task) { return func(t *api.Task) { t.Labels = l } }
	tasks := []api.Task{
		task("Buy milk", "2026-12-05", with("l1")),
		task("Post the parcel", "", with("l1", "l2")),
		task("Hear from the bank", "2026-12-03", with("l2")),
		task("Hold on", "2026-12-04", with("l3")),
		task("Buy bread", "2026-12-01", nil),
		task("Old errand", "2026-12-01", func(t *api.Task) { t.Labels, t.CompletedAt = []string{"l1"}, ptr(int64(1)) }),
	}
	for query, want := range map[string]string{
		"@errands":              "Buy milk,Post the parcel",                            // dated first
		"@ERR":                  "Buy milk,Post the parcel",                            // a name being typed
		"@waiting-for":          "Hear from the bank,Post the parcel",                  // - for a space
		"@wait":                 "Hold on",                                             // the exact name wins over a longer one
		"@wai":                  "Hear from the bank,Hold on,Post the parcel",          // both labels start with it
		"@errands @waiting_for": "Post the parcel",                                     // both labels
		"@errands milk":         "Buy milk",                                            // a label and a word
		"buy @errands":          "Buy milk",                                            // in either order
		"@":                     "Hear from the bank,Hold on,Buy milk,Post the parcel", // any label
		"@nothing":              "",
		"@errands zzz":          "",
	} {
		if got := strings.Join(ids(Search(tasks, nil, labels, today, query)), ","); got != want {
			t.Errorf("Search(%q) = %q, want %q", query, got, want)
		}
	}
	if got := LabelsMatching(labels, "WAI"); len(got) != 2 || got[0].ID != "l3" || got[1].ID != "l2" {
		t.Errorf("LabelsMatching(WAI) = %+v", got)
	}
}

func TestSearchByProject(t *testing.T) {
	projects := map[string]api.Project{
		"p1": {ID: "p1", Name: "Christmas", Position: 2},
		"p2": {ID: "p2", Name: "Home repairs", Position: 1},
		"p3": {ID: "p3", Name: "Home", Position: 3},
		"p4": {ID: "p4", Name: "Christmas 2025", Position: 4, Archived: true},
	}
	labels := map[string]api.Label{"l1": {ID: "l1", Name: "errands"}}
	in := func(p string, l ...string) func(*api.Task) {
		return func(t *api.Task) { t.ProjectID, t.Labels = &p, l }
	}
	tasks := []api.Task{
		task("Buy gifts", "2026-12-20", in("p1", "l1")),
		task("Write cards", "", in("p1")),
		task("Fix the tap", "2026-12-03", in("p2")),
		task("Water the plants", "2026-12-04", in("p3")),
		task("Buy milk", "2026-12-02", nil), // the Inbox
		task("Wrapped up", "2026-12-01", func(t *api.Task) { in("p1")(t); t.CompletedAt = ptr(int64(1)) }),
		task("Lost", "2026-12-01", in("gone")),  // its project isn't loaded
		task("Last year's cards", "", in("p4")), // its project is archived
	}
	for query, want := range map[string]string{
		"#christmas":          "Buy gifts,Write cards",                                                     // dated first
		"#CHR":                "Buy gifts,Write cards",                                                     // a name being typed
		"#home-repairs":       "Fix the tap",                                                               // - for a space
		"#home":               "Water the plants",                                                          // the exact name wins over a longer one
		"#hom":                "Fix the tap,Water the plants",                                              // both projects start with it
		"#christmas buy":      "Buy gifts",                                                                 // a project and a word
		"cards #christmas":    "Write cards",                                                               // in either order
		"#christmas @errands": "Buy gifts",                                                                 // a project and a label
		"#inbox":              "Buy milk",                                                                  // no project
		"#":                   "Lost,Fix the tap,Water the plants,Buy gifts,Last year's cards,Write cards", // any project
		"#christmas #home":    "",                                                                          // a task is in one project
		"#nothing":            "",
	} {
		if got := strings.Join(ids(Search(tasks, projects, labels, today, query)), ","); got != want {
			t.Errorf("Search(%q) = %q, want %q", query, got, want)
		}
	}
	// In OpenTodo's order, the Inbox first.
	var names []string
	for _, p := range ProjectsMatching(projects, "") {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "Inbox,Home repairs,Christmas,Home" {
		t.Errorf("ProjectsMatching() = %s", got)
	}
}

// A month and day is the next time that day comes round, today included:
// February 29th waits for a leap year.
func TestParseDateNextLeapDay(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{"2-29": "2028-02-29", "02/29": "2028-02-29", "12-02": "2026-12-02", "12-01": "2027-12-01"} {
		if got, ok := ParseDate(in, now); !ok || got != want {
			t.Errorf("ParseDate(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
