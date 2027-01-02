// Package fakeserver is an in-memory stand-in for the parts of the OpenTodo
// API that otclip uses. It backs the tests and `go run ./internal/fakeserver/cmd`
// for trying the interface without a real server. Its recurrence handling
// only knows "every day", "every weekday" and "every week", and its quick-add
// parser only the date "next week".
package fakeserver

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
)

// Token is the bearer token the fake server accepts.
const Token = "ot_fake"

// Server is a running fake.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	tasks    map[string]map[string]any
	order    []string
	projects []map[string]any
	labels   []map[string]any
	views    []map[string]any
	sections []map[string]any
	notes    []map[string]any
	noViews  bool
	old      bool
	record   *e2ee.KeyRecord
	key      []byte
	nextID   int
	scope    string
	keepOpen bool
	today    string // the server's local date, as the dates ahead count from
	// review is the personal review row's registers (today's focus), written
	// through sync with last-writer-wins on (ts, device).
	review  map[string]register
	seenOps map[string]bool
	// timer is what else devices write through sync: the preferences of the
	// focus timer, and the time entries. log is every change, for the devices
	// that pull; PageOps is how many go in a page (see sync.go).
	timer     map[string]map[string]anyRegister
	entryIDs  []string // in the order they were made
	log       []api.Op
	PageOps   int
	noEntries bool
	// ClockAhead shifts the fake's clock, to test a device's skew handling.
	ClockAhead time.Duration
	// Writes holds the body of every POST and PATCH, for tests that check
	// what left the client.
	Writes []string
	// failWrites is how many of the next changes (POST, PATCH, DELETE) fail,
	// as a server that is down would; see FailWrites.
	failWrites int
	// BeforePull, when set, runs before each page of a sync that pulls, for a
	// server that takes its time.
	BeforePull func()
	// answering counts the requests being answered, and answered is when the
	// last one was done; see Busy.
	answering atomic.Int32
	answered  atomic.Int64
}

// Busy reports whether a request is being answered, or was a moment ago: what
// asked may go on with another one.
func (s *Server) Busy() bool {
	return s.answering.Load() > 0 || time.Since(time.UnixMilli(s.answered.Load())) < 50*time.Millisecond
}

// FailWrites makes the next n changes fail with 503, as a server that is
// down would, for tests of what the client does then.
func (s *Server) FailWrites(n int) {
	s.mu.Lock()
	s.failWrites = n
	s.mu.Unlock()
}

// Options configure the fake.
type Options struct {
	Today time.Time
	// Passphrase turns on end-to-end encryption: seeded content is stored
	// encrypted under a random account key wrapped with this passphrase.
	Passphrase string
	Iterations int // default 600000
	// Scope is the token's access level: "full" (default) or "read".
	Scope string
	// KeepOpenSubtasks is the account's "keep open subtasks" setting.
	KeepOpenSubtasks bool
	// NoViews makes the fake an older server, with no saved views.
	NoViews bool
	// Old makes the fake a server from before OpenTodo 1.21.1, which can't
	// reopen the subtasks of a repeating task.
	Old bool
	// Demo seeds a fuller account, made to be looked at: `otclip demo` and
	// pictures of otclip. The tests use the smaller one.
	Demo bool
}

type register struct {
	value  string
	ts     int64
	device string
}

// New starts a fake server seeded with a realistic week of tasks.
func New(opt Options) (*Server, error) {
	s := &Server{tasks: map[string]map[string]any{}, review: map[string]register{}, seenOps: map[string]bool{}, timer: map[string]map[string]anyRegister{}, PageOps: 1000, scope: cmp.Or(opt.Scope, "full"), keepOpen: opt.KeepOpenSubtasks, noViews: opt.NoViews, old: opt.Old}
	if opt.Today.IsZero() {
		opt.Today = time.Now()
	}
	s.today = opt.Today.Format(time.DateOnly)
	if opt.Passphrase != "" {
		key := make([]byte, e2ee.KeySize)
		for i := range key {
			key[i] = byte(i*7 + 3)
		}
		it := opt.Iterations
		if it == 0 {
			it = 600_000
		}
		rec, err := e2ee.NewKeyRecord(opt.Passphrase, key, it)
		if err != nil {
			return nil, err
		}
		rec.CreatedAt = 1
		s.record, s.key = &rec, key
	}
	if opt.Demo {
		s.seedDemo(opt.Today)
	} else {
		s.seed(opt.Today)
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s, nil
}

// addView stores a saved view. Its name and query are content, so they are
// encrypted on an encrypted account; f sets its other fields.
func (s *Server) addView(name, query string, f map[string]any) string {
	id := s.id("v")
	v := map[string]any{"id": id, "name": s.seal("view", id, "name", name), "query": s.seal("view", id, "query", query),
		"kind": "list", "position": float64(len(s.views)), "deleted_at": nil}
	for k, val := range f {
		v[k] = val
	}
	s.views = append(s.views, v)
	return id
}

// AddView saves a view, as another device would, and returns its id.
func (s *Server) AddView(name, query string, f map[string]any) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addView(name, query, f)
}

// DeleteView deletes a saved view, as another device would.
func (s *Server) DeleteView(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.views {
		if v["id"] == id {
			v["deleted_at"] = time.Now().UnixMilli()
		}
	}
}

// AddSection adds a section, as another device would, and returns its id.
// An empty projectID makes it a section of the Inbox.
func (s *Server) AddSection(name, projectID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.id("s")
	sec := map[string]any{"id": id, "name": s.seal("section", id, "name", name), "project_id": nil,
		"position": float64(len(s.sections) + 1)}
	if projectID != "" {
		sec["project_id"] = projectID
	}
	s.sections = append(s.sections, sec)
	return id
}

// SetTaskField changes one field of a stored task, as another device would.
// It is for fields that aren't content: nothing is encrypted.
func (s *Server) SetTaskField(id, field string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.tasks[id]; ok {
		t[field] = v
	}
}

// SetProjectField changes one field of a stored project, as SetTaskField does.
func (s *Server) SetProjectField(id, field string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.projects {
		if p["id"] == id {
			p[field] = v
		}
	}
}

// SetToday changes the server's own date (YYYY-MM-DD), which completions,
// skips and the dates ahead count from: a server on UTC is a day ahead in
// the user's evening.
func (s *Server) SetToday(date string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.today = date
}

// Task returns a copy of a stored task, for assertions.
func (s *Server) Task(id string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]any{}
	for k, v := range s.tasks[id] {
		out[k] = v
	}
	return out
}

// Notes returns the text of every note, by title, in plaintext.
func (s *Server) Notes() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for _, n := range s.notes {
		id := n["id"].(string)
		out[s.plain("note", id, "title", n["title"])] = s.plain("note", id, "description", n["description"])
	}
	return out
}

// AddNote stores a note, as the app would, and returns its id.
func (s *Server) AddNote(title, text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.id("n")
	s.notes = append(s.notes, map[string]any{"id": id, "title": s.seal("note", id, "title", title),
		"description": s.seal("note", id, "description", text), "body_version": "1", "created_at": s.now(), "deleted_at": nil})
	return id
}

// Tasks returns a copy of every task, deleted ones too, with its title and
// notes in plaintext.
func (s *Server) Tasks() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]map[string]any, 0, len(s.order))
	for _, id := range s.order {
		row := maps.Clone(s.tasks[id])
		row["title"] = s.plain("task", id, "title", row["title"])
		row["description"] = s.plain("task", id, "description", row["description"])
		out = append(out, row)
	}
	return out
}

// TaskByTitle finds a task by its plaintext title (decrypting when needed).
func (s *Server) TaskByTitle(title string) (string, map[string]any) {
	s.mu.Lock()
	ids := append([]string(nil), s.order...)
	s.mu.Unlock()
	for _, id := range ids {
		t := s.Task(id)
		if s.plain("task", id, "title", t["title"]) == title {
			return id, t
		}
	}
	return "", nil
}

// TasksByTitle lists the ids of the live (not deleted) tasks with a
// plaintext title, in the order they were made.
func (s *Server) TasksByTitle(title string) []string {
	s.mu.Lock()
	ids := append([]string(nil), s.order...)
	s.mu.Unlock()
	var out []string
	for _, id := range ids {
		t := s.Task(id)
		if t["deleted_at"] == nil && s.plain("task", id, "title", t["title"]) == title {
			out = append(out, id)
		}
	}
	return out
}

// Plain returns a stored task's content field (title, description) as
// plaintext, decrypting when needed.
func (s *Server) Plain(id, field string) string {
	return s.plain("task", id, field, s.Task(id)[field])
}

func (s *Server) plain(entity, id, field string, v any) string {
	str, _ := v.(string)
	if s.key != nil && e2ee.IsCiphertext(str) {
		if pt, err := e2ee.Open(s.key, entity, id, field, str); err == nil {
			return pt
		}
	}
	return str
}

func (s *Server) seal(entity, id, field, v string) string {
	if s.key == nil || v == "" {
		return v
	}
	out, err := e2ee.Seal(s.key, entity, id, field, v)
	if err != nil {
		panic(err)
	}
	return out
}

func (s *Server) id(prefix string) string {
	s.nextID++
	return fmt.Sprintf("%s-%04d", prefix, s.nextID)
}

// addTask stores a task as the seeds describe it: its title and notes are
// content, so they are encrypted on an encrypted account; f sets its other
// fields.
func (s *Server) addTask(today time.Time, title string, f map[string]any) string {
	id := s.id("t")
	t := map[string]any{"id": id, "title": s.seal("task", id, "title", title), "priority": 4,
		"position": float64(len(s.order)), "labels": []any{}, "completed_at": nil, "deleted_at": nil,
		"created_at": today.AddDate(0, 0, -3).UnixMilli()}
	for k, v := range f {
		t[k] = v
	}
	if desc, ok := t["description"].(string); ok {
		t["description"] = s.seal("task", id, "description", desc)
	}
	// Where a task came from is an object, or on an encrypted account
	// that object as one ciphertext string.
	if o, ok := t["origin"].(map[string]any); ok && s.key != nil {
		b, _ := json.Marshal(o)
		t["origin"] = s.seal("task", id, "origin", string(b))
	}
	s.tasks[id] = t
	s.order = append(s.order, id)
	return id
}

func (s *Server) seed(today time.Time) {
	d := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	home, work, family := s.id("p"), s.id("p"), s.id("p")
	s.projects = []map[string]any{
		{"id": home, "name": s.seal("project", home, "name", "Home"), "position": 1},
		{"id": work, "name": s.seal("project", work, "name", "Work"), "position": 2},
		// Shared with us by someone else: never encrypted.
		{"id": family, "name": "Family", "position": 3, "owner_id": "u2", "role": "editor"},
	}
	errands, waiting := s.id("l"), s.id("l")
	s.labels = []map[string]any{
		{"id": errands, "name": s.seal("label", errands, "name", "errands")},
		{"id": waiting, "name": s.seal("label", waiting, "name", "waiting for")}, // on no task yet
	}
	add := func(title string, f map[string]any) string { return s.addTask(today, title, f) }
	add("Pay rent", map[string]any{"due": map[string]any{"date": d(-2)}, "priority": 1, "project_id": home})
	add("Standup notes", map[string]any{"due": map[string]any{"date": d(0), "time": "09:30"}, "recurrence": "every weekday", "project_id": work})
	add("Water the plants", map[string]any{"due": map[string]any{"date": d(0)}, "recurrence": "every day", "labels": []any{errands}})
	add("Email Sam about the offsite", map[string]any{"due": map[string]any{"date": d(0)}, "deadline": d(0), "priority": 2, "project_id": work,
		"description": "Dates, budget and who is presenting."})
	add("Buy milk", map[string]any{"due": map[string]any{"date": d(0)}, "labels": []any{errands}, "estimate_minutes": 15})
	add("Read chapter 3", map[string]any{"due": map[string]any{"date": d(0)}, "evening": true})
	add("Already done", map[string]any{"due": map[string]any{"date": d(0)}, "completed_at": today.UnixMilli()})
	add("Dentist appointment", map[string]any{"due": map[string]any{"date": d(1), "time": "14:00"}, "priority": 3})
	add("Renew passport", map[string]any{"due": map[string]any{"date": d(5)}, "priority": 2, "project_id": home,
		"origin": map[string]any{"kind": "email"}})
	add("Weekly review", map[string]any{"due": map[string]any{"date": d(3)}, "recurrence": "every week", "project_id": work})
	trip := add("Plan the trip", map[string]any{"due": map[string]any{"date": d(10)}, "project_id": home})
	add("Book flights", map[string]any{"parent_id": trip, "project_id": home})
	add("Book a hotel", map[string]any{"parent_id": trip, "project_id": home, "due": map[string]any{"date": d(10)}})
	add("Check passport dates", map[string]any{"parent_id": trip, "project_id": home, "completed_at": today.UnixMilli()})
	add("Someday idea", map[string]any{})
	add("Learn the cello", map[string]any{"start": "someday"})
	add("Old shopping list", map[string]any{"labels": []any{errands}, "deleted_at": today.AddDate(0, 0, -1).UnixMilli()})

	view := s.addView
	view("This week", "due <= 6 days", map[string]any{"group_by": "due", "pinned": true})
	view("Errands", "@errands", map[string]any{"group_by": "none", "sort_by": "title"})
	view("Home, by priority", "#Home", map[string]any{"group_by": "priority", "sort_by": "priority", "sort_dir": "desc",
		"show_completed": true, "subtasks": "nested"})
	view("Billable hours", "tracked > 1h", nil)                          // a term otclip can't work out
	view("Weekly review board", "", map[string]any{"kind": "dashboard"}) // not a list
	view("Old view", "p1", map[string]any{"deleted_at": 1})
	sec := s.id("s")
	s.sections = []map[string]any{{"id": sec, "name": s.seal("section", sec, "name", "Bills"), "project_id": home, "position": 1}}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, c, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": c, "message": msg}})
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.answering.Add(1)
	defer func() {
		s.answered.Store(time.Now().UnixMilli())
		s.answering.Add(-1)
	}()
	if r.Header.Get("Authorization") != "Bearer "+Token {
		fail(w, 401, "unauthorized", "")
		return
	}
	if r.Method != http.MethodGet {
		s.mu.Lock()
		down := s.failWrites > 0
		if down {
			s.failWrites--
		}
		s.mu.Unlock()
		if down {
			fail(w, 503, "unavailable", "the server is down")
			return
		}
	}
	var body map[string]any
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		raw := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil && err.Error() != "EOF" {
			fail(w, 400, "bad_request", err.Error())
			return
		}
		b, _ := json.Marshal(raw)
		s.mu.Lock()
		s.Writes = append(s.Writes, r.Method+" "+r.URL.Path+" "+string(b))
		s.mu.Unlock()
		body = raw
		if s.BeforePull != nil && strings.HasSuffix(r.URL.Path, "/sync") && !strings.Contains(string(b), `"push_only"`) {
			s.BeforePull()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/me":
		me := map[string]any{"user": map[string]any{"id": "u1", "name": "Ada", "email": "ada@example.com"},
			"auth":               map[string]any{"method": "token", "scope": s.scope},
			"keep_open_subtasks": s.keepOpen,
			"encryption":         map[string]any{"enabled": s.record != nil, "keyVersion": 0},
			"closed_list": map[string]any{"limit": 0, "focus_date": s.review["focus_date"].value, "focus": s.review["focus"].value,
				"slots_date": "", "slots": ""}}
		if s.record != nil {
			me["encryption"].(map[string]any)["keyVersion"] = s.record.Version
		}
		writeJSON(w, 200, me)
	case path == "/sync" && r.Method == http.MethodPost:
		s.sync(w, body)
	case path == "/time-entries/running":
		writeJSON(w, 200, map[string]any{"entry": s.runningEntry(), "serverTime": s.now()})
	case path == "/time-entries" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"entries": s.entries(), "serverTime": s.now()})
	case path == "/encryption/keys":
		if s.record == nil {
			fail(w, 409, "encryption_disabled", "no key record")
			return
		}
		writeJSON(w, 200, map[string]any{"keys": s.record})
	case path == "/projects":
		writeJSON(w, 200, map[string]any{"projects": s.projects})
	case path == "/views" && r.Method == http.MethodGet && !s.noViews:
		writeJSON(w, 200, map[string]any{"views": s.views})
	case path == "/sections" && r.Method == http.MethodGet && !s.noViews:
		writeJSON(w, 200, map[string]any{"sections": s.sections})
	case path == "/labels" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"labels": s.labels})
	case path == "/labels" && r.Method == http.MethodPost:
		id := s.id("l")
		l := map[string]any{"id": id, "name": body["name"]}
		if l["name"] == nil {
			l["name"] = ""
		}
		s.labels = append(s.labels, l)
		writeJSON(w, 201, l)
	case len(parts) == 2 && parts[0] == "labels" && r.Method == http.MethodPatch:
		for _, l := range s.labels {
			if l["id"] == parts[1] {
				for k, v := range body {
					l[k] = v
				}
				writeJSON(w, 200, l)
				return
			}
		}
		fail(w, 404, "not_found", "no such label")
	case path == "/notes" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"notes": s.notes})
	case parts[0] == "notes" && r.Method != http.MethodGet && s.scope != "full":
		fail(w, 403, "insufficient_scope", "this token can't write")
	case path == "/notes" && r.Method == http.MethodPost:
		n := map[string]any{"id": s.id("n"), "title": body["title"], "description": body["description"],
			"body_version": "1", "created_at": s.now(), "deleted_at": nil}
		s.notes = append(s.notes, n)
		writeJSON(w, 201, n)
	case len(parts) == 2 && parts[0] == "notes" && r.Method == http.MethodPatch:
		for _, n := range s.notes {
			if n["id"] != parts[1] {
				continue
			}
			if v := strings.Trim(r.Header.Get("If-Match"), `"`); v != "" && v != n["body_version"] {
				fail(w, 409, "body_changed", "the note changed after it was read: read it again and retry")
				return
			}
			maps.Copy(n, body)
			n["body_version"] = s.id("v")
			writeJSON(w, 200, n)
			return
		}
		fail(w, 404, "not_found", "no such note")
	case path == "/reminders":
		writeJSON(w, 201, map[string]any{"id": s.id("r")})
	case path == "/quick-add/parse":
		// The one date phrase the fake knows: "next week", a week from today.
		line, _ := body["line"].(string)
		fields := map[string]any{}
		today, _ := body["today"].(string)
		if d, err := time.Parse(time.DateOnly, today); err == nil && strings.HasSuffix(line, " next week") {
			line = strings.TrimSuffix(line, " next week")
			fields["due"] = map[string]any{"date": d.AddDate(0, 0, 7).Format(time.DateOnly)}
		}
		writeJSON(w, 200, map[string]any{"title": line, "fields": fields, "chips": []any{}, "unmatched": []any{}})
	case path == "/tasks" && r.Method == http.MethodGet:
		out := []any{}
		withDeleted := r.URL.Query().Get("include_deleted") == "true"
		for _, id := range s.order {
			if t := s.tasks[id]; t["deleted_at"] == nil || withDeleted {
				out = append(out, t)
			}
		}
		writeJSON(w, 200, map[string]any{"tasks": out})
	case path == "/tasks" && r.Method == http.MethodPost:
		delete(body, "id")
		if !checkRule(w, body) {
			return
		}
		if p, ok := body["parent_id"].(string); ok && p != "" {
			parent, ok := s.tasks[p]
			switch {
			case !ok || parent["deleted_at"] != nil:
				fail(w, 400, "invalid_input", "parent task not found")
				return
			case parent["project_id"] != body["project_id"]:
				fail(w, 400, "invalid_input", "parent must be in the same project")
				return
			}
		}
		id := s.id("t")
		t := map[string]any{"id": id, "title": "", "priority": 4, "labels": []any{}, "position": float64(time.Now().UnixMilli()),
			"completed_at": nil, "deleted_at": nil, "created_at": s.now()}
		for k, v := range body {
			t[k] = v
		}
		s.tasks[id] = t
		s.order = append(s.order, id)
		writeJSON(w, 201, t)
	case len(parts) == 2 && parts[0] == "tasks":
		s.taskRoute(w, r, parts[1], body)
	case len(parts) == 3 && parts[0] == "tasks" && parts[2] == "occurrences" && r.Method == http.MethodGet:
		s.datesAhead(w, r, parts[1])
	case len(parts) >= 4 && parts[0] == "tasks" && parts[2] == "occurrences":
		s.occurrenceRoute(w, r, parts[1], parts[3], parts[4:], body)
	default:
		fail(w, 404, "not_found", "no route "+r.Method+" "+path)
	}
}

func (s *Server) taskRoute(w http.ResponseWriter, r *http.Request, id string, body map[string]any) {
	t, ok := s.tasks[id]
	if !ok {
		fail(w, 404, "not_found", "no such task")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, t)
	case http.MethodDelete:
		t["deleted_at"] = float64(time.Now().UnixMilli())
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPatch:
		if state := s.dateTaken(t, body["due"]); state != "" {
			fail(w, 409, "series_date_taken", "task.due: the occurrence of that date "+state+
				", so this recurring task cannot move there; choose another date")
			return
		}
		if !checkRule(w, body) {
			return
		}
		if c, ok := body["completed_at"]; ok && c != nil && t["recurrence"] != nil && t["completed_at"] == nil {
			// Completing a series: record the occurrence, move the series on.
			due := t["due"].(map[string]any)
			date := due["date"].(string)
			rec := s.record0(t, date)
			rec["completed_at"] = c
			delete(body, "completed_at")
			s.advance(t)
			if t["reopen_subtasks"] == true {
				s.reopenSubtasks(id)
			}
		}
		if e, ok := body["energy"]; ok {
			switch e {
			case nil, "", "deep", "medium", "low", "minimal":
			default:
				fail(w, 400, "invalid_energy", "task.energy must be deep, medium, low or minimal")
				return
			}
		}
		if v, ok := body["reopen_subtasks"]; ok {
			if _, isBool := v.(bool); !isBool || s.old {
				fail(w, 400, "invalid_input", "invalid op: unknown field \"reopen_subtasks\" for task")
				return
			}
		}
		if e, ok := body["estimate_minutes"]; ok && e != nil {
			// An integer from 1 minute to 7 days, or null.
			if n, isNum := e.(float64); !isNum || n != float64(int(n)) || n < 1 || n > 10080 {
				fail(w, 400, "invalid_input", "task.estimate_minutes must be an integer from 1 to 10080")
				return
			}
		}
		if d, ok := body["deadline"]; ok && d != nil {
			// A day, or null.
			s, _ := d.(string)
			if _, err := time.Parse(time.DateOnly, s); err != nil {
				fail(w, 400, "invalid_input", "task.deadline must be a YYYY-MM-DD date")
				return
			}
		}
		for k, v := range body {
			t[k] = v
		}
		writeJSON(w, 200, t)
	default:
		fail(w, 405, "method_not_allowed", "")
	}
}

// reopenSubtasks opens the completed subtasks below id again, at any depth, as
// OpenTodo does when a series with reopen_subtasks moves on: not those with a
// rule of their own, nor those in the Trash.
func (s *Server) reopenSubtasks(id string) {
	for _, kid := range s.order {
		t := s.tasks[kid]
		if t["parent_id"] != id || t["deleted_at"] != nil {
			continue
		}
		if t["recurrence"] == nil {
			t["completed_at"] = nil
		}
		s.reopenSubtasks(kid)
	}
}

// dateTaken says why series t can't be moved to due, as OpenTodo refuses it:
// the occurrence there "is already done", "was skipped" or "was moved". It is
// "" when t isn't a series, due doesn't change its date, or the date is free.
func (s *Server) dateTaken(t map[string]any, due any) string {
	d, ok := due.(map[string]any)
	if !ok || t["recurrence"] == nil {
		return ""
	}
	date, _ := d["date"].(string)
	if cur, _ := t["due"].(map[string]any); cur != nil && cur["date"] == date {
		return ""
	}
	for _, id := range s.order {
		r := s.tasks[id]
		if r["series_id"] != t["id"] || r["occurrence_date"] != date || r["deleted_at"] != nil {
			continue
		}
		switch {
		case r["skipped"] == true:
			return "was skipped"
		case r["completed_at"] != nil:
			return "is already done"
		default:
			return "was moved"
		}
	}
	return ""
}

// ruleStartRe matches the word after "every" in the rules OpenTodo knows: a
// number or ordinal, last, a unit or a weekday.
var ruleStartRe = regexp.MustCompile(`^every (\d+(st|nd|rd|th)?|first|second|third|fourth|last|` +
	`(day|week|month|year|weekday)s?|(mon|tue|wed|thu|fri|sat|sun)[a-z]*)(,| |$)`)

// ruleWordRe matches the words that can be in a rule, in any order: enough to
// refuse a time, a label or a word of the title after one.
var ruleWordRe = regexp.MustCompile(`^(\d+(st|nd|rd|th)?|\d{4}-\d\d-\d\d|first|second|third|fourth|last|` +
	`(day|week|month|year|weekday|time)s?|(mon|tue|wed|thu|fri|sat|sun)[a-z]*|` +
	`(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*|on|the|of|and|for|until|after|completion),?$`)

// checkRule refuses a repeat rule OpenTodo doesn't know, in its words, and
// reports whether body can be saved.
func checkRule(w http.ResponseWriter, body map[string]any) bool {
	rule, _ := body["recurrence"].(string)
	if rule == "" {
		return true
	}
	refuse := func(what, word string) bool {
		fail(w, 400, "invalid_input", fmt.Sprintf("invalid op: task.recurrence invalid recurrence rule: %s %q", what, word))
		return false
	}
	if !ruleStartRe.MatchString(rule) {
		word, _, _ := strings.Cut(strings.TrimPrefix(rule, "every "), " ")
		return refuse("unknown pattern", word)
	}
	for _, word := range strings.Fields(rule)[1:] {
		if !ruleWordRe.MatchString(word) {
			return refuse("unexpected", word)
		}
	}
	return true
}

// record0 creates the occurrence record of series t on date.
func (s *Server) record0(t map[string]any, date string) map[string]any {
	id := s.id("t")
	rec := map[string]any{}
	for k, v := range t {
		rec[k] = v
	}
	rec["id"], rec["series_id"], rec["occurrence_date"], rec["recurrence"] = id, t["id"], date, nil
	rec["title"] = "" // like the server on an encrypted account: no title
	if s.key == nil {
		rec["title"] = t["title"]
	}
	rec["due"] = map[string]any{"date": date}
	s.tasks[id] = rec
	s.order = append(s.order, id)
	return rec
}

// following is the date after d that rule repeats on. The fake knows a few
// rules: every week, every weekday, every N days; any other is every day.
func following(rule any, d time.Time) time.Time {
	r, _ := rule.(string)
	r = strings.TrimSuffix(r, " after completion")
	var n int
	switch {
	case r == "every week":
		return d.AddDate(0, 0, 7)
	case r == "every year":
		return d.AddDate(1, 0, 0)
	case func() bool { _, err := fmt.Sscanf(r, "every %d days", &n); return err == nil && n > 0 }():
		return d.AddDate(0, 0, n)
	}
	d = d.AddDate(0, 0, 1)
	if first, err := time.Parse(time.DateOnly, quickadd.FirstDate(r, d)); err == nil {
		return first // "every weekday", "every friday"
	}
	return d
}

func (s *Server) advance(t map[string]any) {
	due := t["due"].(map[string]any)
	d, _ := time.Parse(time.DateOnly, due["date"].(string))
	d = s.nextDate(t["recurrence"], d)
	nd := map[string]any{"date": d.Format(time.DateOnly)}
	if v, ok := due["time"]; ok {
		nd["time"] = v
	}
	t["due"] = nd
}

// nextDate is where a series due on cur goes when it is completed or skipped,
// as OpenTodo works it out: the next date its rule repeats on, or, when that
// is already past, the first one after today, by the server's own date. The
// rule's own steps keep its rhythm.
func (s *Server) nextDate(rule any, cur time.Time) time.Time {
	d := following(rule, cur)
	if d.Format(time.DateOnly) < s.today {
		for d.Format(time.DateOnly) <= s.today {
			d = following(rule, d)
		}
	}
	return d
}

// datesAhead answers GET /tasks/{id}/occurrences as OpenTodo does: the
// current occurrence, then the dates after it that the series repeats on. An
// overdue series catches up as completing it would: when its next date is
// already past, the first after today follows. A date with a record is listed
// with its state instead.
func (s *Server) datesAhead(w http.ResponseWriter, r *http.Request, id string) {
	t, ok := s.tasks[id]
	if !ok || t["deleted_at"] != nil {
		fail(w, 404, "not_found", "no such task")
		return
	}
	due, _ := t["due"].(map[string]any)
	if t["recurrence"] == nil || t["completed_at"] != nil || due == nil {
		fail(w, 400, "not_recurring", "not a recurring task")
		return
	}
	from, to := cmp.Or(r.URL.Query().Get("from"), s.today), r.URL.Query().Get("to")
	f, err1 := time.Parse(time.DateOnly, from)
	if to == "" {
		to = f.AddDate(0, 0, 30).Format(time.DateOnly)
	}
	e, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || e.Before(f) || e.Sub(f) > 366*24*time.Hour {
		fail(w, 400, "invalid_input", "from and to are dates, at most 366 days apart")
		return
	}
	records := map[string]map[string]any{}
	for _, rid := range s.order {
		if rec := s.tasks[rid]; rec["series_id"] == id && rec["deleted_at"] == nil {
			records[rec["occurrence_date"].(string)] = rec
		}
	}
	out := []any{}
	add := func(date, state string) {
		o := map[string]any{"date": date, "state": state, "series_id": id}
		if v, ok := due["time"]; ok {
			o["time"] = v
		}
		if rec := records[date]; rec != nil {
			o["record_id"] = rec["id"]
			switch {
			case rec["skipped"] == true:
				o["state"] = "skipped"
			case rec["completed_at"] != nil:
				o["state"] = "done"
			default:
				o["state"] = "open"
			}
		}
		out = append(out, o)
	}
	cur, _ := due["date"].(string)
	if cur >= from && cur <= to {
		add(cur, "current")
	}
	d, _ := time.Parse(time.DateOnly, cur)
	d = s.nextDate(t["recurrence"], d)
	for n := 0; n < 31; n++ {
		date := d.Format(time.DateOnly)
		if date > to {
			break
		}
		if date >= from {
			add(date, "projected")
		}
		d = following(t["recurrence"], d)
	}
	writeJSON(w, 200, map[string]any{"series_id": id, "rule": t["recurrence"], "capped": false, "occurrences": out})
}

func (s *Server) occurrenceRoute(w http.ResponseWriter, r *http.Request, id, date string, rest []string, body map[string]any) {
	t, ok := s.tasks[id]
	if !ok || t["recurrence"] == nil {
		fail(w, 400, "not_recurring", "not a recurring task")
		return
	}
	cur, _ := t["due"].(map[string]any)["date"].(string)
	switch {
	case len(rest) == 1 && rest[0] == "skip" && r.Method == http.MethodPost:
		if date == cur {
			s.advance(t)
			writeJSON(w, 200, t)
			return
		}
		rec := s.record0(t, date)
		rec["skipped"], rec["completed_at"] = true, float64(time.Now().UnixMilli())
		writeJSON(w, 200, rec)
	case len(rest) == 0 && r.Method == http.MethodPatch:
		rec := s.record0(t, date)
		for k, v := range body {
			rec[k] = v
		}
		if date == cur {
			s.advance(t)
		}
		writeJSON(w, 200, rec)
	default:
		fail(w, 404, "not_found", "no route")
	}
}

// Key returns the account key of an encrypted fake, for tests.
func (s *Server) Key() []byte { return s.key }

// Focus returns today's focus as stored: its date and comma-separated ids.
func (s *Server) Focus() (date, ids string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.review["focus_date"].value, s.review["focus"].value
}

// SetFocus stores a focus as another device would, stamped ts.
func (s *Server) SetFocus(date, ids string, ts int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.review["focus_date"] = register{date, ts, "other-device"}
	s.review["focus"] = register{ids, ts, "other-device"}
}

func (s *Server) now() int64 { return time.Now().Add(s.ClockAhead).UnixMilli() }
