package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Completion is the result of Complete.
type Completion struct {
	// Next is the series' next date when completing moved a recurring task on
	// instead of completing it; empty otherwise.
	Next string
	// Subtasks is how many open subtasks were completed with the task.
	Subtasks int
	// Undo reopens what the completion completed: the task, or the done
	// record of a series' occurrence, and its subtasks.
	Undo func(ctx context.Context) error
}

// Complete completes t, as OpenTodo's apps do: a recurring series records the
// occurrence as done and moves on; otherwise the task is completed with its
// open subtasks at every depth, unless the account keeps them open
// (KeepOpenSubtasks). Subtasks whose id is in skip are left alone: they are
// already being completed. On a partial failure the returned Completion
// still undoes what was done.
func (s *Store) Complete(ctx context.Context, snap *Snapshot, t api.Task, skip map[string]bool) (*Completion, error) {
	res, err := s.API.CompleteTask(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	out := &Completion{}
	var undos []func(ctx context.Context) error
	out.Undo = func(ctx context.Context) error {
		var errs []error
		for i := len(undos) - 1; i >= 0; i-- {
			errs = append(errs, undos[i](ctx))
		}
		return errors.Join(errs...)
	}
	undos = append(undos, s.reopener(t, res))
	if res.CompletedAt == nil {
		// A series moved on: its subtasks belong to every occurrence.
		if res.Due != nil {
			out.Next = res.Due.Date
		}
		return out, nil
	}
	if snap == nil || snap.KeepOpenSubtasks {
		return out, nil
	}
	for _, sub := range descendants(snap, t.ID) {
		if sub.CompletedAt != nil || skip[sub.ID] {
			continue
		}
		r, err := s.API.CompleteTask(ctx, sub.ID)
		if err != nil {
			return out, fmt.Errorf("completed the task but not all of its subtasks: %w", err)
		}
		undos = append(undos, s.reopener(sub, r))
		out.Subtasks++
	}
	return out, nil
}

// reopener undoes the completion of t, whose answer was res.
func (s *Store) reopener(t api.Task, res *api.Task) func(ctx context.Context) error {
	if t.IsSeries() && res.CompletedAt == nil && t.Due != nil {
		// The series moved on and a done record was written for the
		// occurrence: reopen that record, as the app does.
		date := t.Due.Date
		return func(ctx context.Context) error { return s.reopenRecord(ctx, t.ID, date) }
	}
	return func(ctx context.Context) error {
		_, err := s.API.UpdateTask(ctx, t.ID, map[string]any{"completed_at": nil})
		return err
	}
}

func (s *Store) reopenRecord(ctx context.Context, seriesID, date string) error {
	tasks, err := s.API.Tasks(ctx)
	if err != nil {
		return err
	}
	for _, r := range tasks {
		if r.SeriesID != nil && *r.SeriesID == seriesID && r.OccurrenceDate != nil && *r.OccurrenceDate == date && r.CompletedAt != nil {
			_, err := s.API.UpdateTask(ctx, r.ID, map[string]any{"completed_at": nil})
			return err
		}
	}
	return errors.New("couldn't find the completed occurrence to reopen")
}

// Deletion is the result of Delete.
type Deletion struct {
	Subtasks int // subtasks moved to the Trash with the task
	// Undo takes the task and its subtasks back out of the Trash.
	Undo func(ctx context.Context) error
}

// Delete moves t and its subtasks at every depth, open or completed, to the
// Trash, as the app does; the subtasks go first.
func (s *Store) Delete(ctx context.Context, snap *Snapshot, t api.Task) (*Deletion, error) {
	tasks := descendants(snap, t.ID)
	tasks = append(tasks, t)
	var done []string
	out := &Deletion{Subtasks: len(tasks) - 1}
	out.Undo = func(ctx context.Context) error {
		var errs []error
		for i := len(done) - 1; i >= 0; i-- {
			_, err := s.API.UpdateTask(ctx, done[i], map[string]any{"deleted_at": nil})
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	}
	for _, x := range tasks {
		if err := s.API.DeleteTask(ctx, x.ID); err != nil {
			if len(done) == 0 {
				return nil, err
			}
			return out, fmt.Errorf("moved %d of %d tasks to the Trash: %w", len(done), len(tasks), err)
		}
		done = append(done, x.ID)
	}
	return out, nil
}

// Descendants returns the live (not deleted) subtasks below id at any depth,
// completed ones included.
func (s *Snapshot) Descendants(id string) []api.Task { return descendants(s, id) }
