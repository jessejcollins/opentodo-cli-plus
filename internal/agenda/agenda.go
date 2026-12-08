// Package agenda turns a flat task list into the Today and Upcoming views.
// It is pure (no I/O) so it can be tested with a fixed clock.
package agenda

import (
	"cmp"
	"slices"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Group is a titled run of tasks in a view.
type Group struct {
	Key   string // stable id, e.g. "overdue" or a YYYY-MM-DD date
	Title string
	Tasks []api.Task
	// Flat lists the tasks as they are, instead of putting each subtask
	// under its parent when both are in the group.
	Flat bool
}

// FocusKey is the Key of the Today's focus group.
const FocusKey = "focus"

// focusGroup is the Today's focus group: the open tasks of focus (task ids, in
// their order; any open task can be in it, whatever its date), and their ids
// as a set. The group is nil when the focus is empty.
func focusGroup(tasks []api.Task, focus []string) ([]Group, map[string]bool) {
	byID := make(map[string]api.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	in := map[string]bool{}
	var focused []api.Task
	for _, id := range focus {
		if t, ok := byID[id]; ok && isOpen(t) && !in[id] {
			in[id] = true
			focused = append(focused, t)
		}
	}
	if len(focused) == 0 {
		return nil, in
	}
	return []Group{{Key: FocusKey, Title: "Today’s focus", Tasks: focused}}, in
}

// Today returns today's open tasks: today's focus first, then overdue, the
// day's tasks and This Evening. A task in the focus is listed only there. A
// task is on today when its due date or deadline has come.
func Today(tasks []api.Task, today time.Time, focus []string) []Group {
	day := today.Format(time.DateOnly)
	var overdue, now, evening []api.Task
	groups, inFocus := focusGroup(tasks, focus)
	for _, t := range tasks {
		if !isOpen(t) || inFocus[t.ID] {
			continue
		}
		dueDate, hasDue := "", t.Due != nil && t.Due.Date != ""
		if hasDue {
			dueDate = t.Due.Date
		}
		deadlineHit := t.Deadline != nil && *t.Deadline != "" && *t.Deadline <= day
		switch {
		case hasDue && dueDate < day:
			overdue = append(overdue, t)
		case hasDue && dueDate == day, deadlineHit:
			if t.Evening {
				evening = append(evening, t)
			} else {
				now = append(now, t)
			}
		}
	}
	slices.SortStableFunc(overdue, func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(a.Due.Date, b.Due.Date), byDayOrder(a, b))
	})
	slices.SortStableFunc(now, byDayOrder)
	slices.SortStableFunc(evening, byDayOrder)

	if len(overdue) > 0 {
		groups = append(groups, Group{Key: "overdue", Title: "Overdue", Tasks: overdue})
	}
	groups = append(groups, Group{Key: day, Title: "Today · " + today.Format("Mon Jan 2"), Tasks: now})
	if len(evening) > 0 {
		groups = append(groups, Group{Key: "evening", Title: "This Evening", Tasks: evening})
	}
	return groups
}

// Upcoming returns today's focus first, as in Today, then the open tasks due
// after today and within days days, one group per date. A task in the focus is
// listed only there. A recurring series appears once, on its current due date.
func Upcoming(tasks []api.Task, today time.Time, days int, focus []string) []Group {
	first := today.Format(time.DateOnly)
	last := today.AddDate(0, 0, days).Format(time.DateOnly)
	groups, inFocus := focusGroup(tasks, focus)
	byDate := map[string][]api.Task{}
	for _, t := range tasks {
		if !isOpen(t) || t.Due == nil || t.Due.Date == "" || inFocus[t.ID] {
			continue
		}
		if d := t.Due.Date; d > first && d <= last {
			byDate[d] = append(byDate[d], t)
		}
	}
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	slices.Sort(dates)
	for _, d := range dates {
		ts := byDate[d]
		slices.SortStableFunc(ts, byDayOrder)
		groups = append(groups, Group{Key: d, Title: DayTitle(d, today), Tasks: ts})
	}
	return groups
}

// DayTitle names a date relative to today: "Tomorrow · Sun Dec 6",
// "Tue Dec 8", or with the year when it is not this year's.
func DayTitle(date string, today time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, date, today.Location())
	if err != nil {
		return date
	}
	label := d.Format("Mon Jan 2")
	if d.Year() != today.Year() {
		label = d.Format("Mon Jan 2 2006")
	}
	switch DaysBetween(today, d) {
	case 0:
		return "Today · " + label
	case 1:
		return "Tomorrow · " + label
	case -1:
		return "Yesterday · " + label
	}
	return label
}

// DaysBetween counts calendar days from a to b (b later is positive).
func DaysBetween(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	ua := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	ub := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	return int(ub.Sub(ua).Hours() / 24)
}

func isOpen(t api.Task) bool {
	return t.CompletedAt == nil && t.DeletedAt == nil
}

// byDayOrder sorts within a day: morning, unspecified, afternoon; timed tasks
// by time ahead of untimed ones; then priority (1 first); then manual position.
func byDayOrder(a, b api.Task) int {
	return cmp.Or(
		cmp.Compare(dayPartRank(a), dayPartRank(b)),
		cmp.Compare(timeKey(a), timeKey(b)),
		cmp.Compare(prio(a), prio(b)),
		cmp.Compare(a.Position, b.Position),
		cmp.Compare(a.ID, b.ID),
	)
}

func dayPartRank(t api.Task) int {
	if t.DayPart == nil {
		return 1
	}
	switch *t.DayPart {
	case "morning":
		return 0
	case "afternoon":
		return 2
	}
	return 1
}

func timeKey(t api.Task) string {
	if t.Due != nil && t.Due.Time != "" {
		return t.Due.Time
	}
	return "99:99"
}

func prio(t api.Task) int {
	if t.Priority < 1 || t.Priority > 4 {
		return 4
	}
	return t.Priority
}
