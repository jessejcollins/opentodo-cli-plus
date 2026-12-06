// Package pushsync writes fields that OpenTodo's REST API has no route for,
// such as today's focus on the personal review row, through the write half of
// the sync protocol: a push-only exchange (docs/sync.md, "Push-only devices",
// and docs/build-a-client.md, "Path 2"). It is what the Obsidian plugin does.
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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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
		id, err := uuid()
		if err != nil {
			return nil, err
		}
		d.st = state{Device: id}
	}
	d.st.Server = strings.TrimRight(server, "/")
	return d, nil
}

// ID is the device id written on every op.
func (d *Device) ID() string { return d.st.Device }

// Write sets fields of one entity in a single exchange, for example
// Write(ctx, "review", "me", {"focus": "…"}). Values are sent as JSON.
func (d *Device) Write(ctx context.Context, entity, entityID string, fields map[string]any) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	names := make([]string, 0, len(fields))
	for f := range fields {
		names = append(names, f)
	}
	slices.Sort(names)
	ops := make([]api.Op, 0, len(names))
	for _, f := range names {
		value, err := json.Marshal(fields[f])
		if err != nil {
			return err
		}
		id, err := uuid()
		if err != nil {
			return err
		}
		ops = append(ops, api.Op{ID: id, Entity: entity, EntityID: entityID, Field: f, Value: value, TS: d.next(), Device: d.st.Device})
	}

	// A clock the server finds too far ahead is refused, not clamped
	// (clock_skew): correct it and send the same ops, newly stamped, once more.
	for attempt := 0; ; attempt++ {
		res, err := d.api.Sync(ctx, api.SyncRequest{Device: d.st.Device, Ops: ops, Features: features})
		if err != nil {
			return err
		}
		d.observe(res.ServerTime, false)
		var skewed []int
		var refused []string
		for _, r := range res.Rejected {
			i := slices.IndexFunc(ops, func(o api.Op) bool { return o.ID == r.ID })
			switch {
			case i < 0:
			case r.Reason == "clock_skew":
				skewed = append(skewed, i)
			default:
				refused = append(refused, ops[i].Field+": "+r.Reason)
			}
		}
		if len(refused) > 0 {
			d.save()
			return fmt.Errorf("OpenTodo refused the change (%s)", strings.Join(refused, ", "))
		}
		if len(skewed) == 0 {
			return d.save()
		}
		if attempt > 0 {
			d.save()
			return errors.New("OpenTodo refused the change: this computer's clock is too far ahead of the server's")
		}
		d.observe(res.ServerTime, true)
		retry := make([]api.Op, 0, len(skewed))
		for _, i := range skewed {
			op := ops[i]
			op.TS = d.next()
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
	ahead := maxAhead.Milliseconds()
	if refused {
		ahead /= 2
	}
	if d.st.Clock > serverTime+ahead {
		d.st.Clock = serverTime
	}
}

func (d *Device) save() error {
	data, err := json.MarshalIndent(d.st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(d.path), 0o700); err != nil {
		return err
	}
	tmp := d.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.path)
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

// uuid returns a random UUID (version 4).
func uuid() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
