package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// Journal records how to reverse the task writes made with its context. An
// undo runs with one, so that it can be redone whatever it was made of: each
// write notes what the fields it changes held just before.
type Journal struct {
	steps []func(ctx context.Context) error
}

// stepTimeout is how long each reversed write may take.
const stepTimeout = 30 * time.Second

type journalKey struct{}

// WithJournal returns a context whose writes are recorded in the journal.
func WithJournal(ctx context.Context) (context.Context, *Journal) {
	j := &Journal{}
	return context.WithValue(ctx, journalKey{}, j), j
}

// JournalOf is ctx's journal, or nil.
func JournalOf(ctx context.Context) *Journal {
	j, _ := ctx.Value(journalKey{}).(*Journal)
	return j
}

// Add records what reverses a write just made. A nil journal ignores it.
func (j *Journal) Add(reverse func(ctx context.Context) error) {
	if j != nil {
		j.steps = append(j.steps, reverse)
	}
}

// Empty reports whether nothing was recorded.
func (j *Journal) Empty() bool { return len(j.steps) == 0 }

// Reverse reverses the recorded writes, the last one first. Each has its own
// time limit, so that a change to many tasks isn't cut short. Every step
// sets fields to fixed values, so running it again after an error is safe.
func (j *Journal) Reverse(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	var errs []error
	for _, step := range slices.Backward(j.steps) {
		sctx, cancel := context.WithTimeout(ctx, stepTimeout)
		errs = append(errs, step(sctx))
		cancel()
	}
	return errors.Join(errs...)
}

// unset is what clears the fields that null doesn't clear.
var unset = map[string]any{"title": "", "description": "", "evening": false, "reopen_subtasks": false, "labels": []string{}, "priority": 4}

// reverseOf works out, before fields are written to task id, what puts them
// back. The values are the server's own, so encrypted ones stay encrypted.
func (c *Client) reverseOf(ctx context.Context, id string, fields map[string]any) (func(ctx context.Context) error, error) {
	if v, ok := fields["deleted_at"]; ok && v == nil && len(fields) == 1 {
		// Out of the Trash: back into it.
		return func(ctx context.Context) error { return c.DeleteTask(ctx, id) }, nil
	}
	row := map[string]json.RawMessage{}
	if err := c.do(ctx, http.MethodGet, "/tasks/"+url.PathEscape(id), nil, &row); err != nil {
		return nil, err
	}
	old := make(map[string]any, len(fields))
	for f := range fields {
		if v, ok := row[f]; ok && string(v) != "null" {
			old[f] = v
		} else {
			old[f] = unset[f]
		}
	}
	return func(ctx context.Context) error {
		_, err := c.UpdateTask(ctx, id, old)
		return err
	}, nil
}
