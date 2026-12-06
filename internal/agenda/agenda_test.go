package agenda

import (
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
	g := Search(tasks, today, "  milk BUY ")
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
	}, today, "b")
	if got := ids(ranked); len(got) != 3 || got[0] != "Buy bread" || got[1] != "Plan: book flights" || got[2] != "Email about the offsite" {
		t.Fatalf("ranking = %v", got)
	}
	if g := Search(tasks, today, "   "); len(g.Tasks) != 0 {
		t.Fatalf("an empty query matched %v", ids(g))
	}
}
