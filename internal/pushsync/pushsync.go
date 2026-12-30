// Package pushsync writes fields that OpenTodo's REST API has no route for,
// such as today's focus on the personal review row, through the write half of
// the sync protocol: a push-only exchange (docs/sync.md, "Push-only devices",
// and docs/build-a-client.md, "Path 2"). It is what the Obsidian plugin does.
// Reader reads such fields back, where the REST API doesn't return them.
//
// Each installation is one device with a random id and a hybrid logical clock,
// kept per server in a small file next to the config. Neither is a secret.
package pushsync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

const (
	// skewTolerance is how far the server's clock may differ before the
	// device adopts the difference as its offset.
	skewTolerance = 2 * time.Second
	// maxAhead is how far ahead of the server a stored clock may run before
	// it is pulled back to the server's time.
	maxAhead = 5 * time.Minute
)

var features = []string{"push_only", "clock_skew", "invalid_ops"}

// Path is where the device file for server lives under configDir.
func Path(configDir, server string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(server, "/")))
	return filepath.Join(configDir, "devices", hex.EncodeToString(sum[:8])+".json")
}

type state struct {
	Server string `json:"server"`
	Device string `json:"device"`
	Clock  int64  `json:"clock"`  // last timestamp issued or seen (Unix ms)
	Offset int64  `json:"offset"` // server clock minus ours (ms), when over the tolerance
}

// Device writes ops as this installation.
type Device struct {
	api  *api.Client
	path string

	mu  sync.Mutex
	st  state
	now func() int64 // Unix ms; replaceable in tests
	// offset is st.Offset, for Now, which doesn't wait for an exchange.
	offset atomic.Int64
}

// Open loads the device file at path, or starts a new device for server. The
// file is written on the first successful exchange.
func Open(c *api.Client, path, server string) (*Device, error) {
	d := &Device{api: c, path: path, now: func() int64 { return time.Now().UnixMilli() }}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if json.Unmarshal(data, &d.st) != nil {
			d.st = state{}
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	if !validDevice(d.st.Device) {
		id, err := NewID()
		if err != nil {
			return nil, err
		}
		d.st = state{Device: id}
	}
	d.st.Server = strings.TrimRight(server, "/")
	d.offset.Store(d.st.Offset)
	return d, nil
}

// ID is the device id written on every op.
func (d *Device) ID() string { return d.st.Device }

// Now is the time by the server's clock, as far as the exchanges so far tell,
// in Unix milliseconds: the times that the user's devices compare use it.
func (d *Device) Now() int64 { return d.now() + d.offset.Load() }

// SetClock replaces this computer's clock, for tests, before it is used.
func (d *Device) SetClock(now func() int64) { d.now = now }

// Seen moves the clock past a timestamp read from the server, so that what is
// written next wins over it.
func (d *Device) Seen(ts int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.st.Clock = max(d.st.Clock, ts)
}

// Change is a set of fields to write on one entity.
type Change struct {
	Entity, ID string
	Fields     map[string]any
}

// Refusal is a field that the server wouldn't write, and why.
type Refusal struct{ Entity, ID, Field, Reason string }

// RefusedError is what Write returns when the server refused the change.
type RefusedError []Refusal

func (e RefusedError) Error() string {
	var why []string
	for _, r := range e {
		why = append(why, r.Field+": "+r.Reason)
	}
	return "OpenTodo refused the change (" + strings.Join(why, ", ") + ")"
}

// Write sets fields of one entity in a single exchange, for example
// Write(ctx, "review", "me", {"focus": "…"}). Values are sent as JSON.
func (d *Device) Write(ctx context.Context, entity, entityID string, fields map[string]any) error {
	_, err := d.WriteAll(ctx, []Change{{Entity: entity, ID: entityID, Fields: fields}})
	return err
}

// WriteAll makes several changes in a single exchange, in order, and returns
// what it wrote. When the server refuses some of it the error is a
// RefusedError; the rest is written.
func (d *Device) WriteAll(ctx context.Context, changes []Change) ([]api.Op, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	var ops []api.Op
	for _, c := range changes {
		names := make([]string, 0, len(c.Fields))
		for f := range c.Fields {
			names = append(names, f)
		}
		slices.Sort(names)
		for _, f := range names {
			value, err := json.Marshal(c.Fields[f])
			if err != nil {
				return nil, err
			}
			id, err := NewID()
			if err != nil {
				return nil, err
			}
			ops = append(ops, api.Op{ID: id, Entity: c.Entity, EntityID: c.ID, Field: f, Value: value, TS: d.next(), Device: d.st.Device})
		}
	}
	written := map[string]api.Op{}
	for _, op := range ops {
		written[op.ID] = op
	}
	all := slices.Clone(ops)
	result := func() []api.Op {
		var out []api.Op
		for _, op := range all {
			if w, ok := written[op.ID]; ok {
				out = append(out, w)
			}
		}
		return out
	}
	var refused RefusedError

	// A clock the server finds too far ahead is refused, not clamped
	// (clock_skew): correct it and send the same ops, newly stamped, once more.
	for attempt := 0; ; attempt++ {
		res, err := d.api.Sync(ctx, api.SyncRequest{Device: d.st.Device, Ops: ops, Features: features})
		if err != nil {
			return nil, err
		}
		d.observe(res.ServerTime, false)
		var skewed []int
		for _, r := range res.Rejected {
			i := slices.IndexFunc(ops, func(o api.Op) bool { return o.ID == r.ID })
			switch {
			case i < 0:
			case r.Reason == "clock_skew":
				skewed = append(skewed, i)
			default:
				delete(written, r.ID)
				refused = append(refused, Refusal{ops[i].Entity, ops[i].EntityID, ops[i].Field, r.Reason})
			}
		}
		if len(skewed) == 0 {
			if err := d.save(); err != nil && len(refused) == 0 {
				return result(), err
			}
			if len(refused) > 0 {
				return result(), refused
			}
			return result(), nil
		}
		if attempt > 0 {
			d.save()
			return nil, errors.New("OpenTodo refused the change: this computer's clock is too far ahead of the server's")
		}
		d.observe(res.ServerTime, true)
		retry := make([]api.Op, 0, len(skewed))
		for _, i := range skewed {
			op := ops[i]
			op.TS = d.next()
			written[op.ID] = op
			retry = append(retry, op)
		}
		ops = retry
	}
}

// next is the hybrid logical clock: strictly increasing, never behind the
// (corrected) wall clock.
func (d *Device) next() int64 {
	d.st.Clock = max(d.now()+d.st.Offset, d.st.Clock+1)
	return d.st.Clock
}

// observe applies the server's time after an exchange: adopt its offset when
// the skew is over the tolerance, else none; pull a clock that runs too far
// ahead back to it (half the window after a clock_skew refusal).
func (d *Device) observe(serverTime int64, refused bool) {
	if serverTime <= 0 {
		return
	}
	skew := serverTime - d.now()
	if skew > skewTolerance.Milliseconds() || -skew > skewTolerance.Milliseconds() {
		d.st.Offset = skew
	} else {
		d.st.Offset = 0
	}
	d.offset.Store(d.st.Offset)
	ahead := maxAhead.Milliseconds()
	if refused {
		ahead /= 2
	}
	if d.st.Clock > serverTime+ahead {
		d.st.Clock = serverTime
	}
}

func (d *Device) save() error { return writeFile(d.path, d.st) }

// writeFile keeps v as JSON in a file only the user can read.
func writeFile(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// validDevice reports whether id is usable: 1 to 64 bytes, and none of the
// prefixes the server reserves for its own writers.
func validDevice(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, p := range []string{"server", "agent:", "caldav:", "issues:", "rule:", "calsync:", "public:", "page:"} {
		if strings.HasPrefix(id, p) {
			return false
		}
	}
	return true
}

// NewID returns a random UUID (version 4), as the ids of new things are.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
