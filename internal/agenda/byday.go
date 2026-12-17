package agenda

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// What ByDay adds to its prefix for the groups that aren't a later day's.
const (
	byDayOverdue = "overdue"
	byDayEvening = "evening"
	byDayNone    = "nodate"
)

// ByDay lays out tasks in the order of Today and then Upcoming: overdue, the
// day's tasks (those whose deadline has come too), This Evening, then one
// group for each later day, however far ahead. Tasks with no date come last,
// in OpenTodo's manual order, with those parked in Someday at the very end.
// A subtask with no date of its own stays with its parent when that is in
// tasks. Groups with no task are left out, and each group's key starts with
// prefix.
func ByDay(tasks []api.Task, today time.Time, prefix string) []Group {
	day := today.Format(time.DateOnly)
	byID := make(map[string]api.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	groupOf := func(t api.Task) string {
		// Up the parents while there is no date, at most once through each.
		for range len(tasks) {
			due := dueDate(t)
			switch {
			case due != "" && due < day:
				return byDayOverdue
			case due == day, deadlineCome(t, day):
				if t.Evening {
					return byDayEvening
				}
				return day
			case due != "":
				return due
			}
			p, ok := byID[parentOf(t)]
			if !ok || !GoesWithParent(t, today) {
				break
			}
			t = p
		}
		return byDayNone
	}
	by := map[string][]api.Task{}
	for _, t := range tasks {
		g := groupOf(t)
		by[g] = append(by[g], t)
	}

	var later []string
	for g := range by {
		if len(g) == len(time.DateOnly) && g > day {
			later = append(later, g)
		}
	}
	slices.Sort(later)
	var groups []Group
	add := func(g, title string, order func(a, b api.Task) int) {
		if ts := by[g]; len(ts) > 0 {
			slices.SortStableFunc(ts, order)
			groups = append(groups, Group{Key: prefix + g, Title: title, Tasks: ts})
		}
	}
	add(byDayOverdue, "Overdue", func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(dueDate(a), dueDate(b)), byDayOrder(a, b))
	})
	add(day, DayTitle(day, today), byDayOrder)
	add(byDayEvening, "This Evening", byDayOrder)
	for _, d := range later {
		add(d, DayTitle(d, today), byDayOrder)
	}
	add(byDayNone, "No date", func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(boolRank(IsSomeday(a)), boolRank(IsSomeday(b))), byPosition(a, b))
	})
	return groups
}

// GoesWithParent reports whether t, when it is a subtask, has no day of its
// own in ByDay and so is listed on its parent's.
func GoesWithParent(t api.Task, today time.Time) bool {
	return dueDate(t) == "" && !deadlineCome(t, today.Format(time.DateOnly)) && !IsSomeday(t)
}

// deadlineCome reports whether t's deadline is day or earlier.
func deadlineCome(t api.Task, day string) bool {
	return hasText(t.Deadline) && *t.Deadline <= day
}

// byDayGroup is what ByDay added to the prefix of key, or false when key
// isn't a group of one of the lists it makes.
func byDayGroup(key string) (string, bool) {
	for _, prefix := range []string{LabelKey, ProjectKey, BuiltInKey} {
		if g, ok := strings.CutPrefix(key, prefix); ok {
			return g, true
		}
	}
	return "", false
}

// IsByDay reports whether key is a group of a list ByDay makes: a
// label's, a project's or a built-in view's.
func IsByDay(key string) bool {
	_, ok := byDayGroup(key)
	return ok
}

// IsOverdue reports whether key is an overdue group, in Today or in
// a list ByDay makes.
func IsOverdue(key string) bool {
	g, ok := byDayGroup(key)
	return key == "overdue" || ok && g == byDayOverdue
}

// IsEvening reports whether key is a This Evening group, in Today or in
// a list ByDay makes.
func IsEvening(key string) bool {
	g, ok := byDayGroup(key)
	return key == "evening" || ok && g == byDayEvening
}

// ByDayDate is the day a group of a list ByDay makes stands for:
// today for This Evening, and "" for the groups that aren't one day's.
func ByDayDate(key string, today time.Time) string {
	switch g, ok := byDayGroup(key); {
	case ok && g == byDayEvening:
		return today.Format(time.DateOnly)
	case ok && g != byDayOverdue && g != byDayNone:
		return g
	}
	return ""
}
