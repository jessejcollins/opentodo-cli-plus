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
		task("this-week", "", func(t *api.Task) { t.Sector = ptr("2026-W49") }),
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

// A subtask with no date of its own isn't in Anytime while an open task above
// it is planned or blocked.
func TestAnytimeSubtasksFollowTheirParent(t *testing.T) {
	under := func(parent string) func(*api.Task) { return func(t *api.Task) { t.ParentID = ptr(parent) } }
	for name, c := range map[string]struct {
		parent func(*api.Task)
		want   []string
	}{
		"undated":   {nil, []string{"blocker", "child", "grandchild", "parent"}},
		"due":       {func(t *api.Task) { t.Due = &api.Due{Date: "2026-12-06"} }, []string{"blocker"}},
		"deadline":  {func(t *api.Task) { t.Deadline = ptr("2026-12-20") }, []string{"blocker"}},
		"started":   {func(t *api.Task) { t.Start = ptr("2026-11-01") }, []string{"blocker"}},
		"someday":   {func(t *api.Task) { t.Start = ptr("someday") }, []string{"blocker"}},
		"sector":    {func(t *api.Task) { t.Sector = ptr("2026-W50") }, []string{"blocker"}},
		"blocked":   {func(t *api.Task) { t.BlockedBy = []string{"blocker"} }, []string{"blocker", "parent"}},
		"unblocked": {func(t *api.Task) { t.BlockedBy = []string{"finished", "gone"} }, []string{"blocker", "child", "grandchild", "parent"}},
		"theirs":    {func(t *api.Task) { t.AssigneeID = ptr("sam") }, []string{"blocker", "child", "grandchild"}},
		"completed": {func(t *api.Task) { t.Due, t.CompletedAt = &api.Due{Date: "2026-12-06"}, ptr(int64(1)) }, []string{"blocker", "child", "grandchild"}},
		"in a loop": {func(t *api.Task) { t.ParentID = ptr("grandchild") }, []string{"blocker", "child", "grandchild", "parent"}},
	} {
		tasks := []api.Task{
			task("parent", "", c.parent), task("child", "", under("parent")), task("grandchild", "", under("child")),
			task("blocker", "", nil), task("finished", "", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
		}
		var got []string
		for _, g := range Anytime(tasks, nil, "me") {
			got = append(got, ids(g)...)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: anytime = %v, want %v", name, got, c.want)
		}
	}
}

// A project kept out of Anytime takes its sub-projects along. Nothing else
// leaves its tasks out.
func TestAnytimeLeavesOutKeptProjects(t *testing.T) {
	projects := map[string]api.Project{
		"shop":  {ID: "shop", Name: "Shopping", OutOfAnytime: true},
		"food":  {ID: "food", Name: "Groceries", ParentID: ptr("shop")},
		"fruit": {ID: "fruit", Name: "Fruit", ParentID: ptr("food")},
		"home":  {ID: "home", Name: "Home"},
		"attic": {ID: "attic", Name: "Attic", ParentID: ptr("home"), OutOfAnytime: true},
		"lost":  {ID: "lost", Name: "Lost", ParentID: ptr("gone")},
		"loop":  {ID: "loop", Name: "Loop", ParentID: ptr("loop")},
	}
	var tasks []api.Task
	for id := range projects {
		tasks = append(tasks, task("in-"+id, "", func(t *api.Task) { t.ProjectID = ptr(id) }),
			task("parked-"+id, "", func(t *api.Task) { t.ProjectID, t.Start = ptr(id), ptr("someday") }))
	}
	tasks = append(tasks, task("inbox", "", nil), task("unknown", "", func(t *api.Task) { t.ProjectID = ptr("gone") }))
	var got []string
	for _, g := range Anytime(tasks, projects, "me") {
		got = append(got, ids(g)...)
	}
	slices.Sort(got)
	if want := []string{"in-home", "in-loop", "in-lost", "inbox", "unknown"}; !slices.Equal(got, want) {
		t.Errorf("anytime = %v, want %v", got, want)
	}
	n := 0
	for _, g := range Someday(tasks, projects, "me") {
		n += len(g.Tasks)
	}
	if n != len(projects) {
		t.Errorf("someday lists %d, want all %d", n, len(projects))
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
