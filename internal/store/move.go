package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// ProjectMove is the result of MoveToProject.
type ProjectMove struct {
	Subtasks int  // subtasks moved along with the task
	Detached bool // the task was a subtask and left its parent behind
	// Undo puts every moved task back where it was.
	Undo func(ctx context.Context) error
}

type moved struct {
	task   api.Task
	fields map[string]any // what was written
	undo   map[string]any // what puts it back
}

// MoveToProject moves t, and its subtasks, to the project dest ("" for the
// Inbox). The section is cleared because sections belong to a project. A
// subtask moved on its own is detached from its parent, which stays where it
// is. On an encrypted account, moving into or out of a project someone else
// shares with you rewrites the title and notes in that project's form
// (plaintext in a shared project, encrypted otherwise).
func (s *Store) MoveToProject(ctx context.Context, snap *Snapshot, t api.Task, dest string) (*ProjectMove, error) {
	var destID any // nil means the Inbox
	var destPtr *string
	if dest != "" {
		destID, destPtr = dest, &dest
	}
	res := &ProjectMove{}
	tasks := append([]api.Task{t}, descendants(snap, t.ID)...)
	res.Subtasks = len(tasks) - 1

	plan := make([]moved, 0, len(tasks))
	for i, x := range tasks {
		fields := map[string]any{"project_id": destID, "section_id": nil}
		undo := map[string]any{"project_id": ptrValue(x.ProjectID), "section_id": ptrValue(x.SectionID)}
		if i == 0 && x.ParentID != nil && *x.ParentID != "" {
			fields["parent_id"] = nil
			undo["parent_id"] = *x.ParentID
			res.Detached = true
		}
		if s.key != nil {
			wasShared, isShared := s.sharedProject(snap, x.ProjectID), s.sharedProject(snap, destPtr)
			if wasShared != isShared {
				if err := s.reseal(x, isShared, fields); err != nil {
					return nil, err
				}
				if err := s.reseal(x, wasShared, undo); err != nil {
					return nil, err
				}
			}
		}
		plan = append(plan, moved{task: x, fields: fields, undo: undo})
	}

	done := plan[:0:0]
	res.Undo = func(ctx context.Context) error {
		var errs []error
		for i := len(done) - 1; i >= 0; i-- {
			if _, err := s.API.UpdateTask(ctx, done[i].task.ID, done[i].undo); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
	for _, p := range plan {
		if _, err := s.API.UpdateTask(ctx, p.task.ID, p.fields); err != nil {
			if len(done) == 0 {
				return nil, err
			}
			return res, fmt.Errorf("moved %d of %d tasks: %w", len(done), len(plan), err)
		}
		done = append(done, p)
	}
	return res, nil
}

// reseal writes x's title and notes into fields in the form a project needs:
// plaintext when shared, encrypted otherwise.
func (s *Store) reseal(x api.Task, shared bool, fields map[string]any) error {
	for field, plain := range map[string]string{"title": x.Title, "description": x.Description} {
		if plain == CannotDecrypt || plain == lockedText {
			return fmt.Errorf("%q can't be moved there: its content could not be decrypted", x.Title)
		}
		if plain == "" && field == "description" {
			continue
		}
		v, err := s.seal("task", x.ID, field, plain, shared)
		if err != nil {
			return err
		}
		fields[field] = v
	}
	return nil
}

// descendants returns the live (not deleted) subtasks below id at any depth,
// completed ones included, parents before their own subtasks.
func descendants(snap *Snapshot, id string) []api.Task {
	if snap == nil {
		return nil
	}
	children := map[string][]api.Task{}
	for _, t := range snap.Tasks {
		if t.ParentID != nil && *t.ParentID != "" && t.DeletedAt == nil {
			children[*t.ParentID] = append(children[*t.ParentID], t)
		}
	}
	var out []api.Task
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, c := range children[cur] {
			if !seen[c.ID] {
				seen[c.ID] = true
				out = append(out, c)
				queue = append(queue, c.ID)
			}
		}
	}
	return out
}

func ptrValue(p *string) any {
	if p == nil || *p == "" {
		return nil
	}
	return *p
}
