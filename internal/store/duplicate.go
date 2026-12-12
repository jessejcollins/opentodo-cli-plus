package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
)

// Duplication is the result of Duplicate.
type Duplication struct {
	Copy     *api.Task // the copy of the task itself
	Subtasks int       // open subtasks copied with it
	// Undo moves the copies to the Trash.
	Undo func(ctx context.Context) error
}

// Duplicate copies t and its open subtasks at every depth, as OpenTodo's
// Shift+D does: the copy goes right after t, in the same project, section
// and parent, with the same title, notes, dates, priority, labels, estimate
// and repeat. Completed subtasks, comments, reminders and the assignee are
// not copied. On an encrypted account the title and notes are written
// encrypted for each copy's id, so they are never sent in plaintext.
func (s *Store) Duplicate(ctx context.Context, snap *Snapshot, t api.Task) (*Duplication, error) {
	children := map[string][]api.Task{}
	if snap != nil {
		for _, x := range snap.Tasks {
			if x.ParentID != nil && *x.ParentID != "" && x.DeletedAt == nil && x.CompletedAt == nil {
				children[*x.ParentID] = append(children[*x.ParentID], x)
			}
		}
	}
	for _, c := range children {
		slices.SortStableFunc(c, func(a, b api.Task) int { return cmp.Compare(a.Position, b.Position) })
	}
	// Check every task first, so a copy is never left half made.
	all := append([]api.Task{t}, openDescendants(children, t.ID)...)
	for _, x := range all {
		if Unreadable(x.Title) || Unreadable(x.Description) {
			return nil, fmt.Errorf("%q can't be duplicated: its content could not be decrypted", x.Title)
		}
	}

	var made []string // copies, in the order they were made
	out := &Duplication{}
	out.Undo = func(ctx context.Context) error {
		var errs []error
		for i := len(made) - 1; i >= 0; i-- {
			errs = append(errs, s.API.DeleteTask(ctx, made[i]))
		}
		return errors.Join(errs...)
	}
	var copyTree func(src api.Task, parentID *string, position float64) (*api.Task, error)
	copyTree = func(src api.Task, parentID *string, position float64) (*api.Task, error) {
		c, err := s.copyTask(ctx, snap, src, parentID, position)
		if err != nil {
			return nil, err
		}
		made = append(made, c.ID)
		for _, sub := range children[src.ID] {
			if _, err := copyTree(sub, &c.ID, sub.Position); err != nil {
				return nil, err
			}
			out.Subtasks++
		}
		return c, nil
	}
	c, err := copyTree(t, t.ParentID, positionAfter(snap, t))
	if err != nil {
		if len(made) == 0 {
			return nil, err
		}
		return out, fmt.Errorf("copied %d of %d tasks: %w", len(made), len(all), err)
	}
	out.Copy = c
	return out, nil
}

// copyTask creates one copy of src under parentID at position.
func (s *Store) copyTask(ctx context.Context, snap *Snapshot, src api.Task, parentID *string, position float64) (*api.Task, error) {
	body := map[string]any{"priority": src.Priority, "position": position}
	set := func(k string, v any, ok bool) {
		if ok {
			body[k] = v
		}
	}
	set("project_id", ptrValue(src.ProjectID), src.ProjectID != nil && *src.ProjectID != "")
	set("section_id", ptrValue(src.SectionID), src.SectionID != nil && *src.SectionID != "")
	set("parent_id", ptrValue(parentID), parentID != nil && *parentID != "")
	set("due", src.Due, src.Due != nil)
	set("deadline", src.Deadline, src.Deadline != nil)
	set("start", src.Start, src.Start != nil)
	set("evening", true, src.Evening)
	set("estimate_minutes", src.Estimate, src.Estimate != nil)
	set("recurrence", src.Recurrence, src.IsSeries())
	var labels []string
	for _, id := range src.Labels {
		if _, live := snap.labelOK(id); live {
			labels = append(labels, id)
		}
	}
	set("labels", labels, len(labels) > 0)

	encrypt := s.key != nil && !s.sharedProject(snap, src.ProjectID)
	if !encrypt {
		body["title"] = src.Title
		set("description", src.Description, src.Description != "")
	}
	c, err := s.API.CreateTask(ctx, body)
	if err != nil {
		return nil, err
	}
	if encrypt {
		fields := map[string]any{}
		for field, plain := range map[string]string{"title": src.Title, "description": src.Description} {
			if plain == "" && field == "description" {
				continue
			}
			v, err := e2ee.Seal(s.key, "task", c.ID, field, plain)
			if err != nil {
				_ = s.API.DeleteTask(ctx, c.ID)
				return nil, err
			}
			fields[field] = v
		}
		if _, err := s.API.UpdateTask(ctx, c.ID, fields); err != nil {
			_ = s.API.DeleteTask(ctx, c.ID) // don't leave an untitled task behind
			return nil, fmt.Errorf("writing the encrypted title: %w", err)
		}
	}
	c.Title, c.Description = src.Title, src.Description
	return c, nil
}

// labelOK reports whether id names a live label.
func (s *Snapshot) labelOK(id string) (api.Label, bool) {
	if s == nil {
		return api.Label{}, false
	}
	l, ok := s.Labels[id]
	return l, ok
}

// openDescendants lists the open subtasks below id, parents first.
func openDescendants(children map[string][]api.Task, id string) []api.Task {
	var out []api.Task
	for _, c := range children[id] {
		out = append(out, c)
		out = append(out, openDescendants(children, c.ID)...)
	}
	return out
}

// positionAfter is a position right after t among its siblings (the tasks
// of its project with the same parent): halfway to the next one, or one
// past t when it is last.
func positionAfter(snap *Snapshot, t api.Task) float64 {
	next, found := 0.0, false
	if snap != nil {
		for _, x := range snap.Tasks {
			if x.ID == t.ID || x.DeletedAt != nil || ptrText(x.ProjectID) != ptrText(t.ProjectID) || ptrText(x.ParentID) != ptrText(t.ParentID) {
				continue
			}
			if x.Position > t.Position && (!found || x.Position < next) {
				next, found = x.Position, true
			}
		}
	}
	if !found {
		return t.Position + 1
	}
	return (t.Position + next) / 2
}

func ptrText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
