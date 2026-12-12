package agenda

import (
	"cmp"
	"slices"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// The places beyond Inbox, Today and Upcoming, as OpenTodo has them: Anytime,
// Someday, Completed, the Trash, a label's tasks and a project's tasks.

// Group keys of the places. A project's and a label's groups add the
// project's or section's id after the colon; Completed adds the day.
const (
	AnytimeKey   = "anytime:"
	SomedayKey   = "someday:"
	LabelKey     = "label:"
	ProjectKey   = "project:"
	CompletedKey = "done:"
	TrashKey     = "trash"
)

// IsSomeday reports whether t is parked in Someday.
func IsSomeday(t api.Task) bool { return t.Start != nil && *t.Start == "someday" }

// othersTask reports whether t is assigned to someone other than meID.
// OpenTodo leaves those out of Anytime and Someday.
func othersTask(t api.Task, meID string) bool {
	return t.AssigneeID != nil && *t.AssigneeID != "" && *t.AssigneeID != meID
}

// Anytime is OpenTodo's Anytime: the open tasks with no due date, no
// deadline and no start, for whenever there is time, grouped by project.
func Anytime(tasks []api.Task, projects map[string]api.Project, meID string) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && (t.Due == nil || t.Due.Date == "") && !hasText(t.Deadline) && !hasText(t.Start) && !othersTask(t, meID) {
			in = append(in, t)
		}
	}
	return byProject(in, projects, AnytimeKey)
}

// Someday is the open tasks parked in Someday, grouped by project.
func Someday(tasks []api.Task, projects map[string]api.Project, meID string) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && IsSomeday(t) && !othersTask(t, meID) {
			in = append(in, t)
		}
	}
	return byProject(in, projects, SomedayKey)
}

// LabelGroups is the open tasks with the label labelID, grouped by project.
func LabelGroups(tasks []api.Task, projects map[string]api.Project, labelID string) []Group {
	var in []api.Task
	for _, t := range tasks {
		if isOpen(t) && slices.Contains(t.Labels, labelID) {
			in = append(in, t)
		}
	}
	return byProject(in, projects, LabelKey)
}

// byProject groups tasks by project: those in no project first, as the
// Inbox, then each project in the sidebar's order. Within a group, tasks
// keep OpenTodo's manual order. Empty groups are left out.
func byProject(tasks []api.Task, projects map[string]api.Project, prefix string) []Group {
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

// ProjectGroups is a project's open tasks, each followed by its open
// subtasks, grouped by section as in the project's list: the tasks in no
// section first, then each section in its order. Empty groups are left out.
func ProjectGroups(tasks []api.Task, projectID, projectName string, sections map[string]api.Section) []Group {
	open := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		if isOpen(t) {
			open[t.ID] = true
		}
	}
	children := map[string][]api.Task{}
	var roots []api.Task
	for _, t := range tasks {
		if !isOpen(t) {
			continue
		}
		if p := parentOf(t); p != "" && p != t.ID && open[p] {
			children[p] = append(children[p], t)
		} else if ptrText(t.ProjectID) == projectID {
			roots = append(roots, t)
		}
	}
	slices.SortStableFunc(roots, byPosition)
	bySection := map[string][]api.Task{}
	seen := map[string]bool{}
	var walk func(key string, t api.Task)
	walk = func(key string, t api.Task) {
		if seen[t.ID] {
			return
		}
		seen[t.ID] = true
		bySection[key] = append(bySection[key], t)
		kids := children[t.ID]
		slices.SortStableFunc(kids, byPosition)
		for _, c := range kids {
			walk(key, c)
		}
	}
	for _, t := range roots {
		key := ""
		if id := ptrText(t.SectionID); id != "" {
			if sec, ok := sections[id]; ok && sec.Deleted == nil && sec.ProjectID == projectID {
				key = id
			}
		}
		walk(key, t)
	}
	var used []api.Section
	for id := range bySection {
		if id != "" {
			used = append(used, sections[id])
		}
	}
	slices.SortFunc(used, func(a, b api.Section) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	var groups []Group
	if ts := bySection[""]; len(ts) > 0 {
		title := projectName
		if len(used) > 0 {
			title = "No section"
		}
		groups = append(groups, Group{Key: ProjectKey, Title: title, Tasks: ts})
	}
	for _, sec := range used {
		groups = append(groups, Group{Key: ProjectKey + sec.ID, Title: sec.Name, Tasks: bySection[sec.ID]})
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
