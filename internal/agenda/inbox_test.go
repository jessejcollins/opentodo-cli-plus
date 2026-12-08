package agenda

import (
	"slices"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

func TestInboxHoldsTasksWithNoProjectAndNoPlan(t *testing.T) {
	at := func(pos float64, f func(*api.Task)) func(*api.Task) {
		return func(t *api.Task) {
			t.Position = pos
			if f != nil {
				f(t)
			}
		}
	}
	tasks := []api.Task{
		task("second", "", at(2, nil)),
		task("first", "", at(1, nil)),
		// A deadline alone is no plan.
		task("deadline", "", at(3, func(t *api.Task) { t.Deadline = ptr("2026-12-20") })),
		task("empty-project", "", at(4, func(t *api.Task) { t.ProjectID = ptr("") })),
		// Each of these has a place already.
		task("dated", "2026-12-06", nil),
		task("in-project", "", func(t *api.Task) { t.ProjectID = ptr("p1") }),
		task("someday", "", func(t *api.Task) { t.Start = ptr("someday") }),
		task("deferred", "", func(t *api.Task) { t.Start = ptr("2026-12-20") }),
		task("this-week", "", func(t *api.Task) { t.Sector = ptr("2026-W49") }),
		task("done", "", func(t *api.Task) { t.CompletedAt = ptr(int64(1)) }),
		task("deleted", "", func(t *api.Task) { t.DeletedAt = ptr(int64(1)) }),
	}
	gs := InboxGroups(tasks, nil)
	if len(gs) != 1 || gs[0].Key != InboxKey || gs[0].Title != "Inbox" {
		t.Fatalf("groups = %+v", gs)
	}
	if got, want := ids(gs[0]), []string{"first", "second", "deadline", "empty-project"}; !slices.Equal(got, want) {
		t.Errorf("inbox = %v, want %v", got, want)
	}
	// An empty Inbox still has its group, to say so.
	if gs := InboxGroups(nil, nil); len(gs) != 1 || len(gs[0].Tasks) != 0 {
		t.Errorf("empty inbox = %+v", gs)
	}
}

func TestInboxSubtasksStayWithTheirParent(t *testing.T) {
	child := func(parent string, pos float64, f func(*api.Task)) func(*api.Task) {
		return func(t *api.Task) {
			t.ParentID, t.Position = ptr(parent), pos
			if f != nil {
				f(t)
			}
		}
	}
	tasks := []api.Task{
		task("b", "", func(t *api.Task) { t.Position = 2 }),
		task("a", "", func(t *api.Task) { t.Position = 1 }),
		task("a2", "", child("a", 2, nil)),
		// A subtask's own date doesn't take it from its parent.
		task("a1", "2026-12-06", child("a", 1, nil)),
		task("a1x", "", child("a1", 1, nil)),
		task("a-done", "", child("a", 3, func(t *api.Task) { t.CompletedAt = ptr(int64(1)) })),
		// The subtasks of a planned task leave with it.
		task("planned", "2026-12-06", nil),
		task("planned-sub", "", child("planned", 1, nil)),
		// A subtask whose parent is gone is on its own.
		task("orphan", "", child("missing", 0, func(t *api.Task) { t.Position = 3 })),
	}
	gs := InboxGroups(tasks, nil)
	if got, want := ids(gs[0]), []string{"a", "a1", "a1x", "a2", "b", "orphan"}; !slices.Equal(got, want) {
		t.Errorf("inbox = %v, want %v", got, want)
	}
}

func TestInboxGroupsBySection(t *testing.T) {
	in := func(section string, pos float64) func(*api.Task) {
		return func(t *api.Task) { t.SectionID, t.Position = ptr(section), pos }
	}
	sections := map[string]api.Section{
		"home":    {ID: "home", Name: "Home", Position: 2},
		"work":    {ID: "work", Name: "Work", Position: 1},
		"unused":  {ID: "unused", Name: "Unused", Position: 0},
		"gone":    {ID: "gone", Name: "Gone", Position: 3, Deleted: ptr(int64(1))},
		"project": {ID: "project", Name: "Bills", ProjectID: "p1", Position: 4},
	}
	tasks := []api.Task{
		task("loose", "", nil),
		task("h1", "", in("home", 1)),
		task("w2", "", in("work", 2)),
		task("w1", "", in("work", 1)),
		task("w1-sub", "", func(t *api.Task) { t.ParentID = ptr("w1") }),
		// A section that is deleted, unknown or another project's is none.
		task("was-gone", "", in("gone", 5)),
		task("unknown", "", in("nowhere", 6)),
		task("moved-out", "", in("project", 7)),
	}
	gs := InboxGroups(tasks, sections)
	if len(gs) != 3 {
		t.Fatalf("got %d groups: %+v", len(gs), gs)
	}
	for i, want := range []struct {
		key, title string
		ids        []string
	}{
		{InboxKey, "No section", []string{"loose", "was-gone", "unknown", "moved-out"}},
		{InboxKey + ":work", "Work", []string{"w1", "w1-sub", "w2"}},
		{InboxKey + ":home", "Home", []string{"h1"}},
	} {
		if gs[i].Key != want.key || gs[i].Title != want.title || !slices.Equal(ids(gs[i]), want.ids) {
			t.Errorf("group %d = %s %q %v, want %s %q %v", i, gs[i].Key, gs[i].Title, ids(gs[i]), want.key, want.title, want.ids)
		}
		if !IsInboxGroup(gs[i].Key) {
			t.Errorf("%q isn't seen as an Inbox group", gs[i].Key)
		}
	}
	if IsInboxGroup("2026-12-05") || IsInboxGroup("inboxes") {
		t.Error("other keys are seen as Inbox groups")
	}
}
