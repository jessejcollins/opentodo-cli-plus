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
