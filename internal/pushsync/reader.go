package pushsync

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// Reader follows a few fields of one entity that the REST API doesn't return,
// through the read half of the sync protocol. OpenTodo answers with every
// change in the account since the last time; the reader keeps the fields it
// is for and drops the rest unread. The first time it goes through the whole
// history, a page at a time, and then only through what is new.
//
// It has a device id of its own, which writes nothing: a device isn't sent its
// own changes, and this way the reader also sees those of another otclip on
// the same computer.
type Reader struct {
	api    *api.Client
	path   string
	entity string
	id     string
	fields []string

	// pulling is held for a whole Pull, and mu only to read or change what is
	// under it: the screen asks for that many times a second.
	pulling sync.Mutex
	mu      sync.Mutex
	st      readerState
	head    int64 // where the history ended when the first Pull began
}

type readerState struct {
	Server     string           `json:"server"`
	Device     string           `json:"device"`
	Cursor     int64            `json:"cursor"`
	Generation string           `json:"generation"`
	Copied     bool             `json:"copied"` // the whole history was read once
	Fields     map[string]Value `json:"fields"`
	// Local is what the reader's owner keeps on this computer only.
	Local map[string]int `json:"local,omitempty"`
}

// Value is a field's value, and the change that set it.
type Value struct {
	JSON   json.RawMessage `json:"value"`
	TS     int64           `json:"ts"`
	Device string          `json:"device"`
}

// ReaderPath is the file of the reader that goes with the device file at path.
func ReaderPath(path string) string { return strings.TrimSuffix(path, ".json") + ".timer.json" }

// OpenReader loads what the reader knew, or starts a new one.
func OpenReader(c *api.Client, path, server, entity, id string, fields []string) (*Reader, error) {
	r := &Reader{api: c, path: path, entity: entity, id: id, fields: fields}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if json.Unmarshal(data, &r.st) != nil {
			r.st = readerState{}
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	if !validDevice(r.st.Device) {
		dev, err := NewID()
		if err != nil {
			return nil, err
		}
		r.st = readerState{Device: dev}
	}
	r.st.Server = strings.TrimRight(server, "/")
	return r, nil
}

// Copied reports whether the reader has read the whole history once.
func (r *Reader) Copied() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st.Copied
}

// Value is the field as last read, empty when it was never set.
func (r *Reader) Value(field string) Value {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st.Fields[field]
}

// Local is a number kept on this computer, or 0.
func (r *Reader) Local(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st.Local[name]
}

// SetLocal keeps a number on this computer.
func (r *Reader) SetLocal(name string, v int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st.Local == nil {
		r.st.Local = map[string]int{}
	}
	r.st.Local[name] = v
	return writeFile(r.path, r.st)
}

// Progress is how much of the history was read the first time, from 0 to 1,
// or false while that isn't known.
func (r *Reader) Progress() (float64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st.Copied || r.head <= 0 {
		return 0, false
	}
	return min(1, float64(r.st.Cursor)/float64(r.head)), true
}

// Started reports whether some of the history was read.
func (r *Reader) Started() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.st.Copied || r.st.Cursor > 0
}

// Pull reads what changed since the last time. What it read before an error
// is kept, so the next one goes on from there. The first time can take
// minutes: the other methods don't wait for it.
func (r *Reader) Pull(ctx context.Context) error {
	r.pulling.Lock()
	defer r.pulling.Unlock()
	if !r.Copied() {
		if err := r.findHead(ctx); err != nil {
			return err
		}
	}
	for {
		r.mu.Lock()
		req := api.SyncRequest{Device: r.st.Device, Cursor: r.st.Cursor, Ops: []api.Op{}, Features: []string{"clock_skew"}}
		if !r.st.Copied {
			req.Features = append(req.Features, "latest_docs") // without the history of the notes
		}
		r.mu.Unlock()
		res, err := r.api.Sync(ctx, req)
		if err != nil {
			return err
		}
		if more, err := r.take(res); err != nil || !more {
			return err
		}
	}
}

// findHead asks where the history ends, for Progress. An exchange that only
// pushes, here nothing, says so without sending any of it.
func (r *Reader) findHead(ctx context.Context) error {
	r.mu.Lock()
	req := api.SyncRequest{Device: r.st.Device, Ops: []api.Op{}, Features: features}
	r.mu.Unlock()
	res, err := r.api.Sync(ctx, req)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.head = 0
	if !res.HasMore && len(res.Ops) == 0 { // else an older server, which sent a page
		r.head = res.Cursor
	}
	return nil
}

// take keeps what a page holds, and reports whether there is more to ask for.
func (r *Reader) take(res *api.SyncResponse) (more bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st.Generation != "" && res.Generation != r.st.Generation {
		// The server was restored from a backup: start over.
		r.st = readerState{Server: r.st.Server, Device: r.st.Device, Generation: res.Generation, Local: r.st.Local}
		return true, nil
	}
	before := r.st
	r.st.Generation = res.Generation
	changed := r.apply(res.Ops)
	r.st.Cursor = res.Cursor
	r.st.Copied = r.st.Copied || !res.HasMore
	if changed || before.Cursor != r.st.Cursor || before.Generation != r.st.Generation || before.Copied != r.st.Copied {
		err = writeFile(r.path, r.st)
	}
	return res.HasMore, err
}

// Apply takes in what this installation wrote itself.
func (r *Reader) Apply(ops []api.Op) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.apply(ops) {
		_ = writeFile(r.path, r.st) // only a copy: the next pull reads it again
	}
}

// apply keeps the changes to the reader's fields that win: the latest one, as
// every device decides it.
func (r *Reader) apply(ops []api.Op) bool {
	changed := false
	for _, op := range ops {
		if op.Entity != r.entity || op.EntityID != r.id || !slices.Contains(r.fields, op.Field) {
			continue
		}
		cur, ok := r.st.Fields[op.Field]
		if ok && (op.TS < cur.TS || op.TS == cur.TS && op.Device <= cur.Device) {
			continue
		}
		if r.st.Fields == nil {
			r.st.Fields = map[string]Value{}
		}
		r.st.Fields[op.Field] = Value{JSON: op.Value, TS: op.TS, Device: op.Device}
		changed = true
	}
	return changed
}
