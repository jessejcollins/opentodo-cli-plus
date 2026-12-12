// Package store sits between the UI and the API: it loads a snapshot of tasks,
// projects and labels, decrypts them for an account with end-to-end
// encryption, and encrypts content fields (titles, names) before they are
// written, so plaintext content never reaches the server.
package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
)

// CannotDecrypt is shown in place of a value that fails to decrypt.
const CannotDecrypt = "[Cannot decrypt]"

// lockedText stands in for encrypted content when no key is available.
const lockedText = "🔒 encrypted"

// Store wraps an API client and, for an encrypted account, its account key.
type Store struct {
	API *api.Client
	Me  *api.Me
	// Device writes what the REST API has no route for (today's focus); nil
	// turns those writes off.
	Device *pushsync.Device
	key    []byte // nil unless the account is encrypted and unlocked
}

// New returns a store. key must be the unlocked account key when
// me.Encryption.Enabled, and nil otherwise.
func New(c *api.Client, me *api.Me, key []byte) (*Store, error) {
	if me.Encryption.Enabled && key == nil {
		return nil, errors.New("this account uses end-to-end encryption: run `otclip unlock` first")
	}
	return &Store{API: c, Me: me, key: key}, nil
}

// Encrypted reports whether content is encrypted on this account.
func (s *Store) Encrypted() bool { return s.key != nil }

// Snapshot is everything the views need, decrypted.
type Snapshot struct {
	Tasks         []api.Task
	Projects      map[string]api.Project
	Labels        map[string]api.Label
	ProjectNames  []quickadd.Name
	LabelNames    []quickadd.Name
	DecryptErrors int
	LoadedAt      time.Time
	// Focus is today's focus as stored: the day it was picked on and its task
	// ids in order (completed or deleted ones included). See FocusIDs.
	FocusDate string
	Focus     []string
	// KeepOpenSubtasks: completing a task leaves its open subtasks open.
	KeepOpenSubtasks bool
	// Views is the account's saved views, dashboards included, in the app's
	// order: pinned ones first, then by position. ViewsErr is why they
	// couldn't be loaded, if they couldn't; the rest of the snapshot stands.
	Views    []api.View
	ViewsErr error
	// Sections is every section of the account's projects, by id.
	Sections map[string]api.Section
	// Trash is the deleted tasks, when the load asked for them (TrashLoaded).
	Trash       []api.Task
	TrashLoaded bool
}

// LoadOptions say what a load fetches beyond the usual.
type LoadOptions struct {
	Trash bool // the deleted tasks too, into Snapshot.Trash
}

// FocusIDs returns the focus for day: the stored ids of open, live tasks, in
// order. A focus picked on another day is empty.
func (s *Snapshot) FocusIDs(day string) []string {
	if s == nil || s.FocusDate != day {
		return nil
	}
	open := make(map[string]bool, len(s.Tasks))
	for _, t := range s.Tasks {
		if t.CompletedAt == nil && t.DeletedAt == nil {
			open[t.ID] = true
		}
	}
	var ids []string
	for _, id := range s.Focus {
		if open[id] && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Load fetches tasks, projects and labels concurrently.
func (s *Store) Load(ctx context.Context) (*Snapshot, error) {
	return s.LoadWith(ctx, LoadOptions{})
}

// LoadWith is Load, with what opt asks for as well.
func (s *Store) LoadWith(ctx context.Context, opt LoadOptions) (*Snapshot, error) {
	var (
		wg       sync.WaitGroup
		tasks    []api.Task
		projects []api.Project
		labels   []api.Label
		me       *api.Me
		errs     [4]error
		views    []api.View
		sections []api.Section
		viewsErr error
	)
	wg.Add(6)
	// Saved views and the sections their queries can name. A server too old
	// to have them, or a token that may not read them, doesn't stop the rest.
	go func() { defer wg.Done(); views, viewsErr = s.API.Views(ctx) }()
	var sectionsErr error
	go func() { defer wg.Done(); sections, sectionsErr = s.API.Sections(ctx) }()
	go func() {
		defer wg.Done()
		if opt.Trash {
			tasks, errs[0] = s.API.TasksWithDeleted(ctx)
		} else {
			tasks, errs[0] = s.API.Tasks(ctx)
		}
	}()
	go func() { defer wg.Done(); projects, errs[1] = s.API.Projects(ctx) }()
	go func() { defer wg.Done(); labels, errs[2] = s.API.Labels(ctx) }()
	go func() { defer wg.Done(); me, errs[3] = s.API.Me(ctx) }() // today's focus, subtask setting
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return nil, err
	}

	snap := &Snapshot{
		Projects: make(map[string]api.Project, len(projects)),
		Labels:   make(map[string]api.Label, len(labels)),
		LoadedAt: time.Now(),
	}
	snap.FocusDate = me.ClosedList.FocusDate
	snap.Focus = me.FocusIDs(snap.FocusDate)
	snap.KeepOpenSubtasks = me.KeepOpenSubtasks
	for _, p := range projects {
		if p.Deleted != nil {
			continue
		}
		p.Name = s.open(snap, "project", p.ID, "name", p.Name)
		snap.Projects[p.ID] = p
		if !p.Archived {
			name := quickadd.Name{ID: p.ID, Name: p.Name}
			if p.ParentID != nil {
				name.ParentID = *p.ParentID
			}
			snap.ProjectNames = append(snap.ProjectNames, name)
		}
	}
	for _, l := range labels {
		if l.Deleted != nil {
			continue
		}
		l.Name = s.open(snap, "label", l.ID, "name", l.Name)
		snap.Labels[l.ID] = l
		snap.LabelNames = append(snap.LabelNames, quickadd.Name{ID: l.ID, Name: l.Name})
	}
	titles := make(map[string]string, len(tasks))
	for i := range tasks {
		t := &tasks[i]
		t.Title = s.open(snap, "task", t.ID, "title", t.Title)
		t.Description = s.open(snap, "task", t.ID, "description", t.Description)
		t.Origin = s.origin(snap, t)
		titles[t.ID] = t.Title
	}
	// A view's query can name sections, so the views need them too.
	snap.ViewsErr = cmp.Or(viewsErr, sectionsErr)
	for _, v := range views {
		if v.Deleted != nil {
			continue
		}
		v.Name = s.open(snap, "view", v.ID, "name", v.Name)
		v.Query = s.open(snap, "view", v.ID, "query", v.Query)
		snap.Views = append(snap.Views, v)
	}
	slices.SortStableFunc(snap.Views, func(a, b api.View) int {
		return cmp.Or(cmp.Compare(rank(!a.Pinned), rank(!b.Pinned)), cmp.Compare(a.Position, b.Position),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	snap.Sections = make(map[string]api.Section, len(sections))
	for _, sec := range sections {
		sec.Name = s.open(snap, "section", sec.ID, "name", sec.Name)
		snap.Sections[sec.ID] = sec
	}
	// An occurrence record the server wrote for an encrypted account carries
	// no title until an unlocked app fills it in: show the series' title.
	for i := range tasks {
		t := &tasks[i]
		if t.Title == "" && t.IsOccurrenceRecord() {
			t.Title = titles[*t.SeriesID]
		}
	}
	if opt.Trash {
		snap.TrashLoaded = true
		live := tasks[:0:0]
		for _, t := range tasks {
			if t.DeletedAt != nil {
				snap.Trash = append(snap.Trash, t)
			} else {
				live = append(live, t)
			}
		}
		tasks = live
	}
	snap.Tasks = tasks
	return snap, nil
}

func rank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// origin reads where a task came from: an object, or, on an encrypted
// account, that object as JSON in one ciphertext string. It is nil when the
// task has none, or when it can't be read.
func (s *Store) origin(snap *Snapshot, t *api.Task) *api.Origin {
	raw := t.OriginRaw
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var sealed string
		if json.Unmarshal(raw, &sealed) != nil {
			return nil
		}
		plain := s.decrypt(snap, "task", t.ID, "origin", sealed)
		if Unreadable(plain) {
			return nil
		}
		raw = json.RawMessage(plain)
	}
	var o api.Origin
	if json.Unmarshal(raw, &o) != nil || o.Kind == "" {
		return nil
	}
	api.Clean(&o)
	return &o
}

// open decrypts a content value, and keeps what it shows from steering the
// terminal (see safetext): notes keep their lines, everything else is one
// line. Decrypted text is cleaned here, as the client only cleans what the
// server sent, and plaintext is cleaned again for its single line.
func (s *Store) open(snap *Snapshot, entity, id, field, value string) string {
	if field == "description" {
		return safetext.Text(s.decrypt(snap, entity, id, field, value))
	}
	return safetext.Line(s.decrypt(snap, entity, id, field, value))
}

func (s *Store) decrypt(snap *Snapshot, entity, id, field, value string) string {
	if !e2ee.IsCiphertext(value) {
		return value
	}
	if s.key == nil {
		snap.DecryptErrors++
		return lockedText
	}
	pt, err := e2ee.Open(s.key, entity, id, field, value)
	if err != nil {
		snap.DecryptErrors++
		return CannotDecrypt
	}
	return pt
}

// sharedProject reports whether projectID belongs to someone else. Shared
// projects are never encrypted.
func (s *Store) sharedProject(snap *Snapshot, projectID *string) bool {
	if projectID == nil || *projectID == "" || snap == nil {
		return false
	}
	p, ok := snap.Projects[*projectID]
	if !ok {
		return false
	}
	return (p.OwnerID != "" && p.OwnerID != s.Me.User.ID) || (p.Role != "" && p.Role != "owner")
}

func (s *Store) seal(entity, id, field, plaintext string, shared bool) (string, error) {
	if s.key == nil || shared || plaintext == "" {
		return plaintext, nil
	}
	return e2ee.Seal(s.key, entity, id, field, plaintext)
}

// Unreadable reports whether text stands in for content that couldn't be
// decrypted, or that is locked for want of a key. Saving it back would
// replace the real content with the stand-in.
func Unreadable(text string) bool { return text == CannotDecrypt || text == lockedText }

// SetNotes sets a task's notes (its description), encrypting them when the
// account encrypts. Empty notes remove them.
func (s *Store) SetNotes(ctx context.Context, snap *Snapshot, t api.Task, notes string) error {
	v, err := s.seal("task", t.ID, "description", notes, s.sharedProject(snap, t.ProjectID))
	if err != nil {
		return err
	}
	_, err = s.API.UpdateTask(ctx, t.ID, map[string]any{"description": v})
	return err
}

// Rename sets a task's title, encrypting it when the account encrypts.
func (s *Store) Rename(ctx context.Context, snap *Snapshot, t api.Task, title string) error {
	v, err := s.seal("task", t.ID, "title", title, s.sharedProject(snap, t.ProjectID))
	if err != nil {
		return err
	}
	_, err = s.API.UpdateTask(ctx, t.ID, map[string]any{"title": v})
	return err
}

// Draft is a task to create.
type Draft struct {
	Title  string
	Fields api.QuickAddFields
	// ParentID makes the task a subtask. The caller sets Fields.ProjectID to
	// the parent's project: the server refuses a subtask in another one.
	ParentID string
}

// Create creates a task from d. For an encrypted account the server assigns
// the id first and the title is then written encrypted for that id, so it is
// never sent in plaintext. It returns the new task and non-fatal warnings.
func (s *Store) Create(ctx context.Context, snap *Snapshot, d Draft) (*api.Task, []string, error) {
	f := d.Fields
	body := map[string]any{}
	set := func(k string, v any, ok bool) {
		if ok {
			body[k] = v
		}
	}
	set("due", f.Due, f.Due != nil)
	set("deadline", f.Deadline, f.Deadline != nil)
	set("start", f.Start, f.Start != nil)
	set("evening", f.Evening, f.Evening != nil)
	set("day_part", f.DayPart, f.DayPart != nil)
	set("energy", f.Energy, f.Energy != nil)
	set("project_id", f.ProjectID, f.ProjectID != nil)
	set("priority", f.Priority, f.Priority != nil)
	set("estimate_minutes", f.Estimate, f.Estimate != nil)
	set("recurrence", f.Recurrence, f.Recurrence != nil)
	set("sector", f.Sector, f.Sector != nil)
	set("parent_id", d.ParentID, d.ParentID != "")

	var warnings []string
	if len(f.Labels) > 0 {
		ids := make([]string, 0, len(f.Labels))
		for _, l := range f.Labels {
			id := l.ID
			if id == "" {
				created, err := s.CreateLabel(ctx, l.Name)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("label @%s not created: %v", l.Name, err))
					continue
				}
				id = created.ID
			}
			ids = append(ids, id)
		}
		body["labels"] = ids
	}

	encrypt := s.key != nil && !s.sharedProject(snap, f.ProjectID)
	if !encrypt {
		body["title"] = d.Title
	}
	t, err := s.API.CreateTask(ctx, body)
	if err != nil {
		return nil, warnings, err
	}
	if encrypt {
		v, err := e2ee.Seal(s.key, "task", t.ID, "title", d.Title)
		if err == nil {
			_, err = s.API.UpdateTask(ctx, t.ID, map[string]any{"title": v})
		}
		if err != nil {
			_ = s.API.DeleteTask(ctx, t.ID) // don't leave an untitled task behind
			return nil, warnings, fmt.Errorf("writing the encrypted title: %w", err)
		}
		t.Title = d.Title
	}

	for _, r := range f.Reminders {
		rb := map[string]any{"task_id": t.ID, "kind": r.Kind}
		switch r.Kind {
		case "relative":
			if r.OffsetMinutes == nil {
				continue
			}
			rb["offset_minutes"] = *r.OffsetMinutes
		case "absolute":
			at, err := time.ParseInLocation("2006-01-02 15:04", r.Date+" "+r.Time, time.Local)
			if err != nil {
				continue
			}
			rb["fire_at"] = at.UnixMilli()
		default:
			continue
		}
		if err := s.API.CreateReminder(ctx, rb); err != nil {
			warnings = append(warnings, "reminder not added: "+err.Error())
		}
	}
	// Link attachments carry content (name, url) bound to a server-assigned
	// attachment id, so they are only added for unencrypted accounts; the
	// local parser leaves links in the title.
	if s.key == nil {
		for _, link := range f.Links {
			if err := s.API.AddLink(ctx, t.ID, link); err != nil {
				warnings = append(warnings, "link not attached: "+err.Error())
			}
		}
	}
	if f.SpentMinutes != nil {
		warnings = append(warnings, "time spent is not recorded by otclip")
	}
	return t, warnings, nil
}

// CreateLabel creates a label, encrypting its name when the account encrypts.
func (s *Store) CreateLabel(ctx context.Context, name string) (*api.Label, error) {
	name = strings.TrimSpace(name)
	if s.key == nil {
		return s.API.CreateLabel(ctx, map[string]any{"name": name})
	}
	l, err := s.API.CreateLabel(ctx, map[string]any{})
	if err != nil {
		return nil, err
	}
	v, err := e2ee.Seal(s.key, "label", l.ID, "name", name)
	if err != nil {
		return nil, err
	}
	if err := s.API.UpdateLabel(ctx, l.ID, map[string]any{"name": v}); err != nil {
		return nil, err
	}
	l.Name = name
	return l, nil
}
