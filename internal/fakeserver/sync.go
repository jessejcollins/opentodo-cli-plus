package fakeserver

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// anyRegister is a field with any value, and the change that set it.
type anyRegister struct {
	value  json.RawMessage
	ts     int64
	device string
}

// generation names this server's log, as OpenTodo's does.
const generation = "fake-1"

// The preferences of the focus timer. The fake knows no others.
var focusPrefs = []string{"focus_run", "focus_mode", "focus_work_minutes", "focus_short_break_minutes", "focus_long_break_minutes",
	"focus_long_break_every", "focus_auto_start", "focus_sound", "focus_alert", "focus_presets", "focus_flow_ratio"}

// The fields of a time entry that a device writes.
var entryFields = []string{"task_id", "user_id", "started_at", "ended_at", "device_id", "created_at", "deleted_at", "focus_mode",
	"focus_session", "planned_end_at"}

// refusal says why op can't be written, or "" when it can.
func (s *Server) refusal(op api.Op) string {
	switch {
	case op.Entity == "review" && op.EntityID == "me" && (op.Field == "focus" || op.Field == "focus_date"):
		var v string
		if json.Unmarshal(op.Value, &v) != nil {
			return "invalid"
		}
		return ""
	case op.Entity == "user_prefs" && op.EntityID == "me" && slices.Contains(focusPrefs, op.Field):
		if s.old {
			return "unknown_field"
		}
		return ""
	case op.Entity == "time_entry" && slices.Contains(entryFields, op.Field):
		if s.noEntries {
			return "forbidden"
		}
		return ""
	}
	return "unknown_field"
}

// sync is POST /api/v1/sync for the review row's focus, the focus timer's
// preferences and time entries, with the server's checks that matter to a
// client: scope, device ids, duplicates, clock skew and last-writer-wins.
func (s *Server) sync(w http.ResponseWriter, body map[string]any) {
	if s.scope != "full" {
		fail(w, 403, "insufficient_scope", "this token can't write")
		return
	}
	var req api.SyncRequest
	b, _ := json.Marshal(body)
	if err := json.Unmarshal(b, &req); err != nil || req.Device == "" {
		fail(w, 400, "bad_request", "device is required")
		return
	}
	for _, p := range []string{"server", "agent:", "caldav:", "public:"} {
		if strings.HasPrefix(req.Device, p) {
			fail(w, 400, "invalid_op", "reserved device")
			return
		}
	}
	now := s.now()
	rejected := []api.SyncRejection{}
	applied, dups := 0, 0
	for _, op := range req.Ops {
		if s.seenOps[op.ID] {
			dups++
			continue
		}
		if why := s.refusal(op); why != "" {
			rejected = append(rejected, api.SyncRejection{ID: op.ID, Reason: why})
			continue
		}
		if op.TS > now+5*60*1000 && slices.Contains(req.Features, "clock_skew") {
			rejected = append(rejected, api.SyncRejection{ID: op.ID, Reason: "clock_skew"})
			continue
		}
		s.write(op)
		applied++
	}
	ops, cursor, more := []api.Op{}, int64(len(s.log)), false
	if !slices.Contains(req.Features, "push_only") {
		ops, cursor, more = s.pull(req.Device, req.Cursor)
	}
	writeJSON(w, 200, map[string]any{"applied": applied, "duplicates": dups, "rejected": rejected, "serverTime": now,
		"cursor": cursor, "hasMore": more, "ops": ops, "generation": generation})
}

// write applies op, whichever change came last winning.
func (s *Server) write(op api.Op) {
	s.seenOps[op.ID] = true
	s.log = append(s.log, op)
	if op.Entity == "review" {
		var v string
		_ = json.Unmarshal(op.Value, &v)
		if cur := s.review[op.Field]; op.TS > cur.ts || op.TS == cur.ts && op.Device > cur.device {
			s.review[op.Field] = register{v, op.TS, op.Device}
		}
		return
	}
	key := op.Entity + ":" + op.EntityID
	if s.timer[key] == nil {
		s.timer[key] = map[string]anyRegister{}
		if op.Entity == "time_entry" {
			s.entryIDs = append(s.entryIDs, op.EntityID)
		}
	}
	if cur := s.timer[key][op.Field]; op.TS > cur.ts || op.TS == cur.ts && op.Device > cur.device {
		s.timer[key][op.Field] = anyRegister{op.Value, op.TS, op.Device}
	}
}

// pull returns the changes after cursor that device didn't write.
func (s *Server) pull(device string, cursor int64) ([]api.Op, int64, bool) {
	ops := []api.Op{}
	for ; cursor < int64(len(s.log)); cursor++ {
		if op := s.log[cursor]; op.Device != device {
			if len(ops) == s.PageOps {
				return ops, cursor, true
			}
			ops = append(ops, op)
		}
	}
	return ops, cursor, false
}

// entry is a time entry as the REST API shows it.
func (s *Server) entry(id string) map[string]any {
	f := s.timer["time_entry:"+id]
	get := func(name string) any {
		var v any
		_ = json.Unmarshal(f[name].value, &v)
		return v
	}
	e := map[string]any{"id": id, "taskId": get("task_id"), "userId": get("user_id"), "startedAt": get("started_at"), "endedAt": get("ended_at"), "focus": nil}
	if mode, _ := get("focus_mode").(string); mode != "" {
		e["focus"] = map[string]any{"mode": mode, "session": get("focus_session"), "plannedEndAt": get("planned_end_at")}
	}
	return e
}

// entries are all the time entries, newest first.
func (s *Server) entries() []map[string]any {
	out := []map[string]any{}
	for _, id := range slices.Backward(s.entryIDs) {
		out = append(out, s.entry(id))
	}
	return out
}

// runningEntry is the entry with no end, or nil.
func (s *Server) runningEntry() any {
	for _, e := range s.entries() {
		if e["endedAt"] == nil {
			return e
		}
	}
	return nil
}

// Entries returns the time entries, newest first, as the REST API does.
func (s *Server) Entries() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entries()
}

// Pref returns a stored preference, or nil.
func (s *Server) Pref(field string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v any
	_ = json.Unmarshal(s.timer["user_prefs:me"][field].value, &v)
	return v
}

// WriteAs writes a field as the user's other device would, stamped ts.
func (s *Server) WriteAs(device, entity, id, field string, value any, ts int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(value)
	s.write(api.Op{ID: s.id("op"), Entity: entity, EntityID: id, Field: field, Value: b, TS: ts, Device: device})
}

// RefuseEntries makes the server refuse time entries, as it does for tasks in
// a project that is only shared for reading.
func (s *Server) RefuseEntries(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noEntries = on
}
