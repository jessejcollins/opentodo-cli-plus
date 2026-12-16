package agenda

import (
	"slices"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// A label's and a project's tasks go by day, as in Today and then Upcoming,
// with the undated ones last. today is Saturday, December 5.
func TestLabelAndProjectGroupsByDay(t *testing.T) {
	with := func(parent string, pos float64, f func(*api.Task)) func(*api.Task) {
		return func(t *api.Task) {
			t.ProjectID, t.Labels, t.Position = ptr("p1"), []string{"l1"}, pos
			if parent != "" {
				t.ParentID = ptr(parent)
			}
			if f != nil {
				f(t)
			}
		}
	}
	tasks := []api.Task{
		task("far", "2027-03-01", with("", 1, nil)), // past Upcoming's last day
		task("undated-b", "", with("", 9, nil)),
		task("undated-a", "", with("", 8, nil)),
		task("parked", "", with("", 2, func(t *api.Task) { t.Start = ptr("someday") })),
		task("tomorrow", "2026-12-06", with("", 3, nil)),
		task("tomorrow-timed", "2026-12-06", with("", 4, func(t *api.Task) { t.Due.Time = "09:00" })),
		task("late", "2026-12-04", with("", 1, nil)),
		task("later-still", "2026-12-01", with("", 2, nil)),
		task("today", "2026-12-05", with("", 5, nil)),
		task("urgent", "2026-12-05", with("", 6, func(t *api.Task) { t.Priority = 1 })),
		task("evening", "2026-12-05", with("", 1, func(t *api.Task) { t.Evening = true })),
		task("deadline", "2026-12-20", with("", 7, func(t *api.Task) { t.Deadline = ptr("2026-12-05") })),
		// Subtasks: with no day of their own they stay with their parent.
		task("sub", "", with("tomorrow", 1, nil)),
		task("sub-sub", "", with("sub", 1, nil)),
		task("sub-dated", "2026-12-05", with("tomorrow", 2, nil)),
		task("sub-parked", "", with("tomorrow", 3, func(t *api.Task) { t.Start = ptr("someday") })),
		task("done", "2026-12-05", with("", 1, func(t *api.Task) { t.CompletedAt = ptr(int64(1)) })),
		task("elsewhere", "2026-12-05", nil),
		// Parents in a circle end somewhere.
		task("loop-a", "", with("loop-b", 10, nil)),
		task("loop-b", "", with("loop-a", 11, nil)),
	}
	want := [][]string{
		{"overdue", "Overdue", "later-still", "late"},
		{"2026-12-05", "Today · Sat Dec 5", "urgent", "sub-dated", "today", "deadline"},
		{"evening", "This Evening", "evening"},
		{"2026-12-06", "Tomorrow · Sun Dec 6", "tomorrow-timed", "sub", "sub-sub", "tomorrow"},
		{"2027-03-01", "Mon Mar 1 2027", "far"},
		{"nodate", "No date", "undated-a", "undated-b", "loop-a", "loop-b", "parked", "sub-parked"},
	}
	for prefix, gs := range map[string][]Group{
		LabelKey:   LabelGroups(tasks, "l1", today),
		ProjectKey: ProjectGroups(tasks, "p1", today),
	} {
		var got [][]string
		for _, g := range gs {
			got = append(got, append([]string{g.Key, g.Title}, ids(g)...))
		}
		if !slices.EqualFunc(got, want, func(g, w []string) bool {
			return g[0] == prefix+w[0] && slices.Equal(g[1:], w[1:])
		}) {
			t.Errorf("%s groups = %v, want %v", prefix, got, want)
		}
	}
	if gs := LabelGroups(tasks, "none", today); len(gs) != 0 {
		t.Errorf("no task has the label, got %+v", gs)
	}
}

func TestByDayKeys(t *testing.T) {
	for _, c := range []struct {
		key                     string
		byDay, overdue, evening bool
		date                    string
	}{
		{"overdue", false, true, false, ""},
		{"evening", false, false, true, ""},
		{"2026-12-05", false, false, false, ""},
		{ProjectKey + "overdue", true, true, false, ""},
		{LabelKey + "evening", true, false, true, "2026-12-05"},
		{LabelKey + "2026-12-09", true, false, false, "2026-12-09"},
		{ProjectKey + "nodate", true, false, false, ""},
		{ViewKey + "label:l1", false, false, false, ""},
	} {
		if IsByDay(c.key) != c.byDay || IsOverdue(c.key) != c.overdue || IsEvening(c.key) != c.evening || ByDayDate(c.key, today) != c.date {
			t.Errorf("%s: by day %v, overdue %v, evening %v, date %q", c.key, IsByDay(c.key), IsOverdue(c.key), IsEvening(c.key), ByDayDate(c.key, today))
		}
	}
}
