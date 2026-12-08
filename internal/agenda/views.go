package agenda

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// ViewKey starts the Key of every group of a saved view.
const ViewKey = "view:"

// ViewCompletedKey is the Key of a saved view's Completed group.
const ViewCompletedKey = ViewKey + "completed"

const viewDueKey = ViewKey + "due:"

// IsViewGroup reports whether key is a group of a saved view.
func IsViewGroup(key string) bool { return strings.HasPrefix(key, ViewKey) }

// ViewGroupDate is the due date a group of a view grouped by due date
// stands for, or "" for any other group.
func ViewGroupDate(key string) string {
	if d, ok := strings.CutPrefix(key, viewDueKey); ok && len(d) == len(time.DateOnly) {
		return d
	}
	return ""
}

// ViewGroups lays out the tasks a saved view matched as the view asks:
// grouped by its group_by and ordered by its sort_by, the way OpenTodo
// documents them. Groups with no task are left out. With splitDone, completed
// tasks go to a Completed group at the end, the latest first; without it they
// are grouped like the others.
func ViewGroups(tasks []api.Task, v api.View, projects map[string]api.Project, labels map[string]api.Label, today time.Time, splitDone bool) []Group {
	projOrder, projPath := projectTree(projects)
	projRank := make(map[string]int, len(projOrder))
	for i, id := range projOrder {
		projRank[id] = i + 1 // the Inbox is 0
	}
	projectOf := func(t api.Task) string {
		if t.ProjectID != nil {
			if _, ok := projects[*t.ProjectID]; ok {
				return *t.ProjectID
			}
		}
		return ""
	}
	order := viewOrder(v, func(t api.Task) int { return projRank[projectOf(t)] })

	var listed, done []api.Task
	for _, t := range tasks {
		if splitDone && t.CompletedAt != nil {
			done = append(done, t)
		} else {
			listed = append(listed, t)
		}
	}
	slices.SortStableFunc(listed, order)

	var groups []Group
	byKey := map[string]int{}
	put := func(key, title string, t api.Task) {
		i, ok := byKey[key]
		if !ok {
			i = len(groups)
			byKey[key] = i
			groups = append(groups, Group{Key: key, Title: title})
		}
		groups[i].Tasks = append(groups[i].Tasks, t)
	}
	// rank orders the groups; within a group the tasks keep the view's order.
	rank := map[string]float64{}
	day := today.Format(time.DateOnly)
	byDay := func(t api.Task, date, none, noneTitle string) {
		switch {
		case date == "":
			rank[none] = 3
			put(none, noneTitle, t)
		case date < day:
			rank[ViewKey+"earlier"] = 0
			put(ViewKey+"earlier", "Earlier", t)
		default:
			key := ViewKey + "day:" + date
			if none == ViewKey+"nodate" {
				key = viewDueKey + date
			}
			d, _ := time.ParseInLocation(time.DateOnly, date, today.Location())
			rank[key] = 1 + float64(DaysBetween(today, d))/1e6
			put(key, DayTitle(date, today), t)
		}
	}

	for _, t := range listed {
		switch v.GroupBy {
		case "none":
			put(ViewKey+"all", "Tasks", t)
		case "due":
			date := ""
			if t.Due != nil {
				date = t.Due.Date
			}
			byDay(t, date, ViewKey+"nodate", "No date")
		case "deadline":
			date := ""
			if t.Deadline != nil {
				date = *t.Deadline
			}
			byDay(t, date, ViewKey+"nodeadline", "No deadline")
		case "priority":
			p := prio(t)
			key := ViewKey + "p" + string(rune('0'+p))
			rank[key] = float64(p)
			put(key, "Priority "+string(rune('0'+p)), t)
		case "label":
			n := 0
			for _, id := range t.Labels {
				if l, ok := labels[id]; ok {
					key := ViewKey + "label:" + id
					rank[key] = 0
					put(key, "@"+l.Name, t)
					n++
				}
			}
			if n == 0 {
				rank[ViewKey+"nolabel"] = 1
				put(ViewKey+"nolabel", "No label", t)
			}
		default: // project, and any grouping this version doesn't know
			id := projectOf(t)
			key := ViewKey + "project:" + id
			rank[key] = float64(projRank[id])
			title := "Inbox"
			if id != "" {
				title = projPath[id]
			}
			put(key, title, t)
		}
	}
	if v.GroupBy == "label" {
		// Labels in the account's order, then by name.
		labelOf := func(key string) api.Label { return labels[strings.TrimPrefix(key, ViewKey+"label:")] }
		slices.SortStableFunc(groups, func(a, b Group) int {
			la, lb := labelOf(a.Key), labelOf(b.Key)
			return cmp.Or(cmp.Compare(rank[a.Key], rank[b.Key]), cmp.Compare(la.Position, lb.Position),
				cmp.Compare(strings.ToLower(la.Name), strings.ToLower(lb.Name)), cmp.Compare(la.ID, lb.ID))
		})
	} else {
		slices.SortStableFunc(groups, func(a, b Group) int { return cmp.Compare(rank[a.Key], rank[b.Key]) })
	}

	if len(done) > 0 {
		slices.SortStableFunc(done, func(a, b api.Task) int {
			return cmp.Or(cmp.Compare(*b.CompletedAt, *a.CompletedAt), cmp.Compare(a.ID, b.ID))
		})
		groups = append(groups, Group{Key: ViewCompletedKey, Title: "Completed", Tasks: done})
	}
	flat := v.Subtasks != "nested"
	for i := range groups {
		groups[i].Flat = flat
	}
	return groups
}

// projectTree returns the projects in the sidebar's order (each project's
// sub-projects after it, by position), and each one's path, such as
// "Work › Client A".
func projectTree(projects map[string]api.Project) (order []string, path map[string]string) {
	children := map[string][]api.Project{}
	for _, p := range projects {
		parent := ""
		if p.ParentID != nil {
			if _, ok := projects[*p.ParentID]; ok && *p.ParentID != p.ID {
				parent = *p.ParentID
			}
		}
		children[parent] = append(children[parent], p)
	}
	for _, c := range children {
		slices.SortFunc(c, func(a, b api.Project) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
		})
	}
	path = make(map[string]string, len(projects))
	var walk func(parent, prefix string)
	walk = func(parent, prefix string) {
		for _, p := range children[parent] {
			if _, seen := path[p.ID]; seen {
				continue
			}
			path[p.ID] = prefix + p.Name
			order = append(order, p.ID)
			walk(p.ID, path[p.ID]+" › ")
		}
	}
	walk("", "")
	// Projects whose parents form a loop have no root: list them at the end.
	var rest []api.Project
	for _, p := range projects {
		if _, seen := path[p.ID]; !seen {
			rest = append(rest, p)
		}
	}
	slices.SortFunc(rest, func(a, b api.Project) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	for _, p := range rest {
		path[p.ID] = p.Name
		order = append(order, p.ID)
	}
	return order, path
}

// viewOrder is the comparison a view's sort_by and sort_dir ask for. A task
// without the value sorted by comes last in either direction. Ties, and the
// orders otclip doesn't have (urgency, a custom field), fall back to the
// default: by due date, ascending.
func viewOrder(v api.View, projRank func(api.Task) int) func(a, b api.Task) int {
	desc := v.SortDir == "desc"
	dueKey := func(t api.Task) (string, bool) {
		if t.Due == nil || t.Due.Date == "" {
			return "", false
		}
		return t.Due.Date + " " + timeKey(t), true
	}
	byDue := func(a, b api.Task, desc bool) int {
		ka, oka := dueKey(a)
		kb, okb := dueKey(b)
		return missingLast(ka, kb, oka, okb, desc)
	}
	tie := func(a, b api.Task) int {
		return cmp.Or(byDue(a, b, false), cmp.Compare(prio(a), prio(b)), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	}
	manual := make(map[string]int, len(v.ManualOrder))
	for i, id := range v.ManualOrder {
		if _, ok := manual[id]; !ok {
			manual[id] = i
		}
	}
	var first func(a, b api.Task) int
	switch v.SortBy {
	case "priority":
		// Ascending is by importance, so priority 4 first; descending lists
		// priority 1 first.
		first = func(a, b api.Task) int { return missingLast(-prio(a), -prio(b), true, true, desc) }
	case "position":
		// The view's own order: the tasks placed by hand, then the rest in
		// project order.
		first = func(a, b api.Task) int {
			ia, oka := manual[a.ID]
			ib, okb := manual[b.ID]
			return cmp.Or(missingLast(ia, ib, oka, okb, false), cmp.Compare(projRank(a), projRank(b)),
				cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
		}
	case "created":
		first = func(a, b api.Task) int { return missingLast(a.CreatedAt, b.CreatedAt, true, true, desc) }
	case "deadline":
		first = func(a, b api.Task) int {
			da, db := "", ""
			if a.Deadline != nil {
				da = *a.Deadline
			}
			if b.Deadline != nil {
				db = *b.Deadline
			}
			return missingLast(da, db, da != "", db != "", desc)
		}
	case "title":
		first = func(a, b api.Task) int {
			return missingLast(strings.ToLower(a.Title), strings.ToLower(b.Title), true, true, desc)
		}
	case "", "due":
		first = func(a, b api.Task) int { return byDue(a, b, desc) }
	default:
		first = func(a, b api.Task) int { return 0 }
	}
	return func(a, b api.Task) int { return cmp.Or(first(a, b), tie(a, b)) }
}

// missingLast compares two values that may be missing: a missing one sorts
// after a present one whichever way the present ones are ordered.
func missingLast[T cmp.Ordered](a, b T, aok, bok, desc bool) int {
	switch {
	case aok && bok:
		if desc {
			return cmp.Compare(b, a)
		}
		return cmp.Compare(a, b)
	case aok:
		return -1
	case bok:
		return 1
	}
	return 0
}
