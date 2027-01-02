package agenda

import (
	"cmp"
	"slices"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// The places beyond Inbox, Today and Upcoming, as OpenTodo has them: Anytime,
// Someday, Completed, the Trash, a label's tasks and a project's tasks.

// Group keys of the places. Anytime's and Someday's groups add the
// project's id after the colon, and Completed's the day. A label's, a
// project's and a built-in view's add what ByDay does.
const (
	AnytimeKey   = "anytime:"
	SomedayKey   = "someday:"
	LabelKey     = "label:"
	ProjectKey   = "project:"
	CompletedKey = "done:"
	TrashKey     = "trash"
	BuiltInKey   = "builtin:" // one of otclip's own views, by day
	UndatedKey   = "undated:" // its view of the tasks with no due date, by project
)

// IsSomeday reports whether t is parked in Someday.
func IsSomeday(t api.Task) bool { return t.Start != nil && *t.Start == "someday" }

// othersTask reports whether t is assigned to someone other than meID.
// OpenTodo leaves those out of Anytime and Someday.
func othersTask(t api.Task, meID string) bool {
	return t.AssigneeID != nil && *t.AssigneeID != "" && *t.AssigneeID != meID
}

// planned reports whether t has a day or a period: a due date, a deadline, a
// start (Someday is one) or a time sector.
func planned(t api.Task) bool {
	return t.Due != nil && t.Due.Date != "" || hasText(t.Deadline) || hasText(t.Start) || hasText(t.Sector)
}

// Anytime is OpenTodo's Anytime: the open tasks that aren't planned, for
// whenever there is time, grouped by project. A subtask is left out while an
// open task above it is planned, or waits for another open task: it is found
// under that task. So are the tasks of a project kept out of Anytime.
func Anytime(tasks []api.Task, projects map[string]api.Project, meID string) []Group {
	byID := make(map[string]api.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	waits := func(t api.Task) bool {
		return slices.ContainsFunc(t.BlockedBy, func(id string) bool {
			b, ok := byID[id]
			return ok && isOpen(b)
		})
	}
	held := func(t api.Task) bool {
		seen := map[string]bool{t.ID: true}
		for id := parentOf(t); id != "" && !seen[id]; {
			seen[id] = true
			up, ok := byID[id]
			if !ok {
				return false
			}
			if isOpen(up) && (planned(up) || waits(up)) {
				return true
			}
			id = parentOf(up)
		}
		return false
	}
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && !planned(t) && !othersTask(t, meID) && !outOfAnytime(t, projects) && !held(t) {
			in = append(in, t)
		}
	}
	return ByProject(in, projects, AnytimeKey)
}

// outOfAnytime reports whether t is in a project kept out of Anytime, or in a
// sub-project of one.
func outOfAnytime(t api.Task, projects map[string]api.Project) bool {
	seen := map[string]bool{}
	for id := ptrText(t.ProjectID); id != "" && !seen[id]; id = ptrText(projects[id].ParentID) {
		if projects[id].OutOfAnytime {
			return true
		}
		seen[id] = true
	}
	return false
}

// Someday is the open tasks parked in Someday, grouped by project.
func Someday(tasks []api.Task, projects map[string]api.Project, meID string) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && IsSomeday(t) && !othersTask(t, meID) {
			in = append(in, t)
		}
	}
	return ByProject(in, projects, SomedayKey)
}

// LabelGroups is the open tasks with the label labelID, by day as ByDay
// groups them.
func LabelGroups(tasks []api.Task, labelID string, today time.Time) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && slices.Contains(t.Labels, labelID) {
			in = append(in, t)
		}
	}
	return ByDay(in, today, LabelKey)
}

// ProjectGroups is a project's open tasks, by day as ByDay groups them.
func ProjectGroups(tasks []api.Task, projectID string, today time.Time) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && ptrText(t.ProjectID) == projectID {
			in = append(in, t)
		}
	}
	return ByDay(in, today, ProjectKey)
}

// ByProject groups tasks by project: those in no project first, as the
// Inbox, then each project in the sidebar's order. Within a group, tasks
// keep OpenTodo's manual order. Empty groups are left out.
func ByProject(tasks []api.Task, projects map[string]api.Project, prefix string) []Group {
	by := map[string][]api.Task{}
	for _, t := range tasks {
		pid := ptrText(t.ProjectID)
		if _, ok := projects[pid]; !ok {
			pid = ""
		}
		by[pid] = append(by[pid], t)
	}
	order, path := projectTree(projects)
	var groups []Group
	add := func(pid, title string) {
		ts := by[pid]
		if len(ts) == 0 {
			return
		}
		slices.SortStableFunc(ts, byPosition)
		groups = append(groups, Group{Key: prefix + pid, Title: title, Tasks: ts})
	}
	add("", "Inbox")
	for _, pid := range order {
		add(pid, path[pid])
	}
	return groups
}

// Completed is what was completed, newest first, grouped by the day it was
// completed on. Skipped occurrences aren't listed: nothing was done.
func Completed(tasks []api.Task, today time.Time) []Group {
	var done []api.Task
	for _, t := range tasks {
		if t.CompletedAt != nil && t.DeletedAt == nil && !t.Skipped {
			done = append(done, t)
		}
	}
	slices.SortStableFunc(done, func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(*b.CompletedAt, *a.CompletedAt), cmp.Compare(a.ID, b.ID))
	})
	var groups []Group
	for _, t := range done {
		day := time.UnixMilli(*t.CompletedAt).In(today.Location()).Format(time.DateOnly)
		if n := len(groups); n > 0 && groups[n-1].Key == CompletedKey+day {
			groups[n-1].Tasks = append(groups[n-1].Tasks, t)
			continue
		}
		groups = append(groups, Group{Key: CompletedKey + day, Title: DayTitle(day, today), Tasks: []api.Task{t}, Flat: true})
	}
	return groups
}

// Trash is the deleted tasks, the most recently deleted first.
func Trash(deleted []api.Task) []Group {
	var ts []api.Task
	for _, t := range deleted {
		if t.DeletedAt != nil {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		return nil
	}
	slices.SortStableFunc(ts, func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(*b.DeletedAt, *a.DeletedAt), cmp.Compare(a.ID, b.ID))
	})
	return []Group{{Key: TrashKey, Title: "Trash", Tasks: ts, Flat: true}}
}

func byPosition(a, b api.Task) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
}
