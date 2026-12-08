package agenda

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// layout is a view's groups as "Title: id id | Title: id".
func layout(groups []Group) string {
	var out []string
	for _, g := range groups {
		out = append(out, g.Title+": "+strings.Join(ids(g), " "))
	}
	return strings.Join(out, " | ")
}

func TestViewGroups(t *testing.T) {
	projects := map[string]api.Project{
		"home":   {ID: "home", Name: "Home", Position: 2},
		"work":   {ID: "work", Name: "Work", Position: 1},
		"client": {ID: "client", Name: "Client A", Position: 5, ParentID: ptr("work")},
	}
	labels := map[string]api.Label{
		"errand": {ID: "errand", Name: "errand", Position: 2},
		"call":   {ID: "call", Name: "call", Position: 1},
	}
	tasks := []api.Task{
		task("inbox", "2026-12-05", nil),
		task("home", "2026-12-06", func(t *api.Task) { t.ProjectID = ptr("home"); t.Labels = []string{"errand", "call"} }),
		task("work", "2026-12-01", func(t *api.Task) { t.ProjectID = ptr("work"); t.Priority = 1; t.Deadline = ptr("2026-12-09") }),
		task("client", "", func(t *api.Task) { t.ProjectID = ptr("client"); t.Priority = 2; t.Labels = []string{"call"} }),
		task("gone", "2026-12-09", func(t *api.Task) { t.ProjectID = ptr("deleted-project"); t.Labels = []string{"deleted-label"} }),
	}
	for groupBy, want := range map[string]string{
		// Inbox first, then the projects as the sidebar has them, a
		// sub-project under its parent. A project that is gone reads as the Inbox.
		"project": "Inbox: inbox gone | Work: work | Work › Client A: client | Home: home",
		"":        "Inbox: inbox gone | Work: work | Work › Client A: client | Home: home",
		"board":   "Inbox: inbox gone | Work: work | Work › Client A: client | Home: home", // unknown: the default
		"due":     "Earlier: work | Today · Sat Dec 5: inbox | Tomorrow · Sun Dec 6: home | Wed Dec 9: gone | No date: client",
		// Nothing before today has a deadline here, so there is no Earlier.
		"deadline": "Wed Dec 9: work | No deadline: inbox home gone client",
		"priority": "Priority 1: work | Priority 2: client | Priority 4: inbox home gone",
		// A task under each of its labels, the labels in the account's order.
		"label": "@call: home client | @errand: home | No label: work inbox gone",
		"none":  "Tasks: work inbox home gone client",
	} {
		got := ViewGroups(tasks, api.View{GroupBy: groupBy}, projects, labels, today, false)
		if layout(got) != want {
			t.Errorf("group_by %q:\n got %s\nwant %s", groupBy, layout(got), want)
		}
		for _, g := range got {
			if !IsViewGroup(g.Key) || !g.Flat {
				t.Errorf("group_by %q: group %+v isn't a flat view group", groupBy, g)
			}
		}
	}
	// Only a dated group of a view grouped by due date stands for a due date.
	dates := map[string]string{"Earlier": "", "Tomorrow · Sun Dec 6": "2026-12-06", "Wed Dec 9": "2026-12-09", "No date": ""}
	for _, g := range ViewGroups(tasks, api.View{GroupBy: "due"}, projects, labels, today, false) {
		if want, ok := dates[g.Title]; ok && ViewGroupDate(g.Key) != want {
			t.Errorf("ViewGroupDate(%q) = %q, want %q", g.Key, ViewGroupDate(g.Key), want)
		}
	}
	for _, g := range ViewGroups(tasks, api.View{GroupBy: "deadline"}, projects, labels, today, false) {
		if ViewGroupDate(g.Key) != "" {
			t.Errorf("a deadline group has a due date: %q", g.Key)
		}
	}
	if ViewGroupDate("2026-12-09") != "" || ViewGroupDate(SearchKey) != "" || IsViewGroup("overdue") {
		t.Error("a group of Today or the search passes for a view's")
	}
}

func TestViewOrder(t *testing.T) {
	tasks := []api.Task{
		task("b", "2026-12-07", func(t *api.Task) { t.Priority = 2; t.CreatedAt = 30; t.Title = "beta"; t.Position = 3 }),
		task("a", "2026-12-06", func(t *api.Task) {
			t.Priority = 4
			t.CreatedAt = 20
			t.Title = "Alpha"
			t.Deadline = ptr("2026-12-20")
			t.Position = 1
		}),
		task("timed", "2026-12-06", func(t *api.Task) {
			t.Due.Time = "09:00"
			t.Priority = 3
			t.CreatedAt = 10
			t.Title = "delta"
			t.Deadline = ptr("2026-12-10")
			t.Position = 2
		}),
		task("undated", "", func(t *api.Task) { t.Priority = 1; t.CreatedAt = 40; t.Title = "Gamma"; t.Position = 0 }),
	}
	for _, c := range []struct {
		by, dir, want string
		manual        []string
	}{
		// By due date, a timed task ahead of the day's others; no date last.
		{by: "", want: "timed a b undated"},
		{by: "due", dir: "asc", want: "timed a b undated"},
		{by: "due", dir: "desc", want: "b a timed undated"}, // no date still last
		// For priority, descending lists priority 1 first.
		{by: "priority", dir: "desc", want: "undated b timed a"},
		{by: "priority", dir: "asc", want: "a timed b undated"},
		{by: "created", want: "timed a b undated"},
		{by: "created", dir: "desc", want: "undated b a timed"},
		{by: "deadline", want: "timed a b undated"}, // then, with no deadline, by due date
		{by: "deadline", dir: "desc", want: "a timed b undated"},
		{by: "title", want: "a b timed undated"}, // Alpha beta delta Gamma, whatever the case
		{by: "title", dir: "desc", want: "undated timed b a"},
		// The view's own order, then the tasks never placed, in their projects' order.
		{by: "position", manual: []string{"b", "missing", "undated"}, want: "b undated a timed"},
		{by: "position", want: "undated a timed b"},
		// Orders otclip doesn't have show the default, not its reverse.
		{by: "urgency", dir: "desc", want: "timed a b undated"},
		{by: "field:6f1c1b8e-0000-4000-8000-000000000000", want: "timed a b undated"},
	} {
		v := api.View{GroupBy: "none", SortBy: c.by, SortDir: c.dir, ManualOrder: c.manual}
		if got := layout(ViewGroups(tasks, v, nil, nil, today, false)); got != "Tasks: "+c.want {
			t.Errorf("sort_by %q %s: got %s, want %s", c.by, c.dir, got, c.want)
		}
	}
}

func TestViewGroupsCompletedAndNesting(t *testing.T) {
	tasks := []api.Task{
		task("parent", "2026-12-06", nil),
		child("sub", "parent", "", nil),
		task("done-early", "2026-12-01", func(t *api.Task) { t.CompletedAt = ptr(int64(100)) }),
		task("done-late", "2026-12-07", func(t *api.Task) { t.CompletedAt = ptr(int64(200)) }),
	}
	// A view that also shows completed tasks keeps them apart, the latest first.
	v := api.View{GroupBy: "none", Subtasks: "nested"}
	got := ViewGroups(tasks, v, nil, nil, today, true)
	if want := "Tasks: parent sub | Completed: done-late done-early"; layout(got) != want {
		t.Errorf("show completed: got %s, want %s", layout(got), want)
	}
	if got[len(got)-1].Key != ViewCompletedKey {
		t.Errorf("the Completed group's key is %q", got[len(got)-1].Key)
	}
	// "nested" leaves the nesting to the list; otherwise the view is flat.
	for _, g := range got {
		if g.Flat {
			t.Errorf("a nested view's group %q is flat", g.Title)
		}
	}
	// When the query asks for completed tasks, they are grouped like the rest.
	got = ViewGroups(tasks, api.View{GroupBy: "due"}, nil, nil, today, false)
	want := "Earlier: done-early | Tomorrow · Sun Dec 6: parent | Mon Dec 7: done-late | No date: sub"
	if layout(got) != want {
		t.Errorf("completed in the query: got %s, want %s", layout(got), want)
	}
	// No task, no group.
	if got := ViewGroups(nil, api.View{}, nil, nil, today, true); len(got) != 0 {
		t.Errorf("an empty view has groups: %s", fmt.Sprint(got))
	}
}
