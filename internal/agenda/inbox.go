package agenda

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// InboxKey is the Key of the Inbox's group of tasks outside any section. A
// section's group has InboxKey, a colon and the section's id.
const InboxKey = "inbox"

// IsInboxGroup reports whether key is a group of the Inbox.
func IsInboxGroup(key string) bool {
	return key == InboxKey || strings.HasPrefix(key, InboxKey+":")
}

// InInbox reports whether t, a task with no parent, is in the Inbox as
// OpenTodo has it: open, in no project and with no plan. A due date, a start
// (a date or Someday) or a time sector is a plan. A deadline alone is not.
func InInbox(t api.Task) bool {
	return isOpen(t) && !hasText(t.ProjectID) && (t.Due == nil || t.Due.Date == "") &&
		!hasText(t.Start) && !hasText(t.Sector)
}

// InboxGroups returns the Inbox: the open tasks with no project and no plan, in
// manual order, each followed by its open subtasks, which stay with their
// parent whatever their own dates. The first group holds the tasks outside
// any section and is always there; then comes one group per section of the
// Inbox that has tasks, in the sections' order.
func InboxGroups(tasks []api.Task, sections map[string]api.Section) []Group {
	open := make(map[string]bool, len(tasks))
	children := map[string][]api.Task{}
	for _, t := range tasks {
		if isOpen(t) {
			open[t.ID] = true
		}
	}
	var roots []api.Task
	for _, t := range tasks {
		if !isOpen(t) {
			continue
		}
		// A subtask whose parent is gone or done stands on its own.
		if p := parentOf(t); p != "" && p != t.ID && open[p] {
			children[p] = append(children[p], t)
		} else if InInbox(t) {
			roots = append(roots, t)
		}
	}
	byPosition := func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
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
			// Only a live section of the Inbox itself: a task keeps no
			// section of the project it was moved out of.
			if sec, ok := sections[id]; ok && sec.Deleted == nil && sec.ProjectID == "" {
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
	title := "Inbox"
	if len(used) > 0 {
		title = "No section"
	}
	groups := []Group{{Key: InboxKey, Title: title, Tasks: bySection[""]}}
	for _, sec := range used {
		groups = append(groups, Group{Key: InboxKey + ":" + sec.ID, Title: sec.Name, Tasks: bySection[sec.ID]})
	}
	return groups
}

func hasText(s *string) bool { return ptrText(s) != "" }

func ptrText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
