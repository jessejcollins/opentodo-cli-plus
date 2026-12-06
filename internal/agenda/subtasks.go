package agenda

import (
	"cmp"
	"slices"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Progress is how many of a task's direct subtasks are done.
type Progress struct{ Done, Total int }

// ProgressOf returns the progress of every task with subtasks, over its
// direct, non-deleted subtasks, as OpenTodo shows it (“1/3”).
func ProgressOf(tasks []api.Task) map[string]Progress {
	out := map[string]Progress{}
	for _, t := range tasks {
		if p := parentOf(t); p != "" && t.DeletedAt == nil {
			pr := out[p]
			pr.Total++
			if t.CompletedAt != nil {
				pr.Done++
			}
			out[p] = pr
		}
	}
	return out
}

// Children returns the direct, non-deleted subtasks of id: open ones first,
// each part in manual order.
func Children(tasks []api.Task, id string) []api.Task {
	var out []api.Task
	for _, t := range tasks {
		if parentOf(t) == id && t.DeletedAt == nil {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b api.Task) int {
		return cmp.Or(cmp.Compare(boolRank(a.CompletedAt != nil), boolRank(b.CompletedAt != nil)),
			cmp.Compare(a.Position, b.Position))
	})
	return out
}

// WithoutKept leaves out the kept subtasks: open tasks with a completed
// ancestor, left open because the account keeps open subtasks (or because
// something completed only the parent). OpenTodo lists them nowhere but in
// their parent's subtasks. A deleted or missing ancestor ends the walk.
func WithoutKept(tasks []api.Task) []api.Task {
	byID := make(map[string]api.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	kept := func(t api.Task) bool {
		if !isOpen(t) {
			return false
		}
		seen := map[string]bool{t.ID: true}
		for id := parentOf(t); id != "" && !seen[id]; {
			seen[id] = true
			up, ok := byID[id]
			if !ok || up.DeletedAt != nil {
				return false
			}
			if up.CompletedAt != nil {
				return true
			}
			id = parentOf(up)
		}
		return false
	}
	out := make([]api.Task, 0, len(tasks))
	for _, t := range tasks {
		if !kept(t) {
			out = append(out, t)
		}
	}
	return out
}

// Nest orders a group's tasks so that each subtask follows its parent when
// both are in the group, as OpenTodo's Nest subtasks does, and returns each
// task's depth (0 for the top level). Top-level tasks keep their order, and
// subtasks keep it under their parent. A subtask whose parent is not in the
// group stays at the top level.
func Nest(tasks []api.Task) ([]api.Task, []int) {
	in := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		in[t.ID] = true
	}
	children := map[string][]api.Task{}
	var roots []api.Task
	for _, t := range tasks {
		if p := parentOf(t); p != "" && p != t.ID && in[p] {
			children[p] = append(children[p], t)
		} else {
			roots = append(roots, t)
		}
	}
	out := make([]api.Task, 0, len(tasks))
	depth := make([]int, 0, len(tasks))
	done := make(map[string]bool, len(tasks))
	var walk func(t api.Task, d int)
	walk = func(t api.Task, d int) {
		if done[t.ID] {
			return
		}
		done[t.ID] = true
		out, depth = append(out, t), append(depth, d)
		for _, c := range children[t.ID] {
			walk(c, d+1)
		}
	}
	for _, t := range roots {
		walk(t, 0)
	}
	// Parents that form a cycle have no root: list them at the top level.
	for _, t := range tasks {
		walk(t, 0)
	}
	return out, depth
}

func parentOf(t api.Task) string {
	if t.ParentID == nil {
		return ""
	}
	return *t.ParentID
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
