package agenda

import (
	"slices"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

func TestAnytimeAndSomeday(t *testing.T) {
	projects := map[string]api.Project{"p1": {ID: "p1", Name: "Home", Position: 1}}
	tasks := []api.Task{
		task("undated", "", nil),
		task("in-home", "", func(t *api.Task) { t.ProjectID = ptr("p1") }),
		task("mine", "", func(t *api.Task) { t.AssigneeID = ptr("me") }),
		task("theirs", "", func(t *api.Task) { t.AssigneeID = ptr("sam") }),
		task("dated", "2026-12-06", nil),
		task("deadline", "", func(t *api.Task) { t.Deadline = ptr("2026-12-20") }),
		task("deferred", "", func(t *api.Task) { t.Start = ptr("2026-12-20") }),
		task("parked", "", func(t *api.Task) { t.Start = ptr("someday") }),
		task("parked-theirs", "", func(t *api.Task) { t.Start = ptr("someday"); t.AssigneeID = ptr("sam") }),
		task("done", "", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
	}
	gs := Anytime(tasks, projects, "me")
	if len(gs) != 2 || gs[0].Title != "Inbox" || gs[1].Title != "Home" || gs[1].Key != AnytimeKey+"p1" {
		t.Fatalf("anytime groups = %+v", gs)
	}
	if got, want := ids(gs[0]), []string{"mine", "undated"}; !slices.Equal(got, want) {
		t.Errorf("anytime = %v, want %v", got, want)
	}
	gs = Someday(tasks, projects, "me")
	if len(gs) != 1 || !slices.Equal(ids(gs[0]), []string{"parked"}) {
		t.Errorf("someday = %+v", gs)
	}
}

func TestProjectGroupsBySection(t *testing.T) {
	sections := map[string]api.Section{
		"s2":   {ID: "s2", Name: "Later", ProjectID: "p1", Position: 2},
		"s1":   {ID: "s1", Name: "Now", ProjectID: "p1", Position: 1},
		"gone": {ID: "gone", Name: "Gone", ProjectID: "p1", Deleted: ptr(int64(1))},
	}
	in := func(sec string, pos float64) func(*api.Task) {
		return func(t *api.Task) {
			t.ProjectID, t.Position = ptr("p1"), pos
			if sec != "" {
				t.SectionID = ptr(sec)
			}
		}
	}
	tasks := []api.Task{
		task("later", "", in("s2", 1)),
		task("now-b", "", in("s1", 2)),
		task("now-a", "", in("s1", 1)),
		task("loose", "", in("", 1)),
		task("in-gone", "", in("gone", 2)),
		task("sub", "", func(t *api.Task) { in("", 0)(t); t.ParentID = ptr("now-a") }),
		task("elsewhere", "", nil),
		task("done", "", func(t *api.Task) { in("", 3)(t); t.CompletedAt = ptr(int64(1)) }),
	}
	gs := ProjectGroups(tasks, "p1", "Home", sections)
	var got [][]string
	for _, g := range gs {
		got = append(got, append([]string{g.Title}, ids(g)...))
	}
	want := [][]string{{"No section", "loose", "in-gone"}, {"Now", "now-a", "sub", "now-b"}, {"Later", "later"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("groups = %v, want %v", got, want)
	}
	// With no sections, the one group is the project's.
	if gs := ProjectGroups([]api.Task{task("loose", "", in("", 1))}, "p1", "Home", nil); len(gs) != 1 || gs[0].Title != "Home" {
		t.Errorf("groups = %+v", gs)
	}
}

func TestCompletedByDay(t *testing.T) {
	today := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	at := func(d time.Time) func(*api.Task) {
		return func(t *api.Task) { t.CompletedAt = ptr(d.UnixMilli()) }
	}
	tasks := []api.Task{
		task("yesterday", "", at(today.AddDate(0, 0, -1))),
		task("this-morning", "", at(today.Add(-6*time.Hour))),
		task("just-now", "", at(today)),
		task("skipped", "", func(t *api.Task) { at(today)(t); t.Skipped = true }),
		task("open", "", nil),
	}
	gs := Completed(tasks, today)
	if len(gs) != 2 || gs[0].Key != CompletedKey+"2026-12-02" || gs[1].Title != "Yesterday · Tue Dec 1" {
		t.Fatalf("groups = %+v", gs)
	}
	if got, want := ids(gs[0]), []string{"just-now", "this-morning"}; !slices.Equal(got, want) {
		t.Errorf("today = %v, want %v", got, want)
	}
}
