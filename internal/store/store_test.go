package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
)

func setup(t *testing.T, encrypted bool) (*fakeserver.Server, *Store) {
	t.Helper()
	return setupWith(t, encrypted, fakeserver.Options{})
}

func setupWith(t *testing.T, encrypted bool, opt fakeserver.Options) (*fakeserver.Server, *Store) {
	t.Helper()
	if encrypted {
		opt.Passphrase, opt.Iterations = "correct horse", 1000
	}
	srv, err := fakeserver.New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	c, err := api.New(srv.URL, fakeserver.Token, "test")
	if err != nil {
		t.Fatal(err)
	}
	me, err := c.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	st, err := New(c, me, srv.Key())
	if err != nil {
		t.Fatal(err)
	}
	if st.Device, err = pushsync.Open(c, filepath.Join(t.TempDir(), "device.json"), srv.URL); err != nil {
		t.Fatal(err)
	}
	return srv, st
}

func titles(s *Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, t := range s.Tasks {
		out[t.Title] = true
	}
	return out
}

func TestEncryptedLoadDecrypts(t *testing.T) {
	srv, st := setup(t, true)
	if _, raw := srv.TaskByTitle("Pay rent"); !e2ee.IsCiphertext(raw["title"].(string)) {
		t.Fatal("fake did not store ciphertext")
	}
	snap, err := st.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.DecryptErrors != 0 {
		t.Fatalf("%d decrypt errors", snap.DecryptErrors)
	}
	if ts := titles(snap); !ts["Pay rent"] || !ts["Water the plants"] {
		t.Fatalf("titles not decrypted: %v", ts)
	}
	var names []string
	for _, p := range snap.Projects {
		names = append(names, p.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "Home") {
		t.Fatalf("project names not decrypted: %v", names)
	}
	for _, task := range snap.Tasks {
		if strings.Contains(task.Description, "enc:") || strings.Contains(task.Title, "enc:") {
			t.Fatalf("ciphertext left in %+v", task)
		}
	}
}

func TestLockedAccountIsRefused(t *testing.T) {
	srv, _ := setup(t, true)
	c, _ := api.New(srv.URL, fakeserver.Token, "test")
	me, _ := c.Me(context.Background())
	if _, err := New(c, me, nil); err == nil {
		t.Fatal("store opened an encrypted account without a key")
	}
}

func TestEncryptedWritesNeverSendPlaintext(t *testing.T) {
	srv, st := setup(t, true)
	ctx := context.Background()
	snap, err := st.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	prio := 2
	created, warnings, err := st.Create(ctx, snap, Draft{
		Title: "Secret surprise party",
		Fields: api.QuickAddFields{
			Due:      &api.Due{Date: "2026-12-24"},
			Priority: &prio,
			Labels:   []api.QuickAddLabel{{Name: "confidential"}},
		},
	})
	if err != nil || len(warnings) > 0 {
		t.Fatalf("Create: %v %v", err, warnings)
	}
	if err := st.Rename(ctx, snap, *created, "Secret party, renamed"); err != nil {
		t.Fatal(err)
	}
	for _, w := range srv.Writes {
		for _, secret := range []string{"Secret", "surprise", "confidential", "renamed"} {
			if strings.Contains(w, secret) {
				t.Errorf("plaintext %q sent to the server: %s", secret, w)
			}
		}
	}
	raw := srv.Task(created.ID)
	got, err := e2ee.Open(srv.Key(), "task", created.ID, "title", raw["title"].(string))
	if err != nil || got != "Secret party, renamed" {
		t.Fatalf("stored title = %q, %v", got, err)
	}
	snap, _ = st.Load(ctx)
	if !titles(snap)["Secret party, renamed"] {
		t.Fatal("new task not readable after reload")
	}
}

func TestOccurrenceRecordTakesSeriesTitle(t *testing.T) {
	srv, st := setup(t, true)
	ctx := context.Background()
	id, _ := srv.TaskByTitle("Water the plants")
	if _, err := st.API.CompleteTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	snap, err := st.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, task := range snap.Tasks {
		if task.IsOccurrenceRecord() && *task.SeriesID == id {
			n++
			if task.Title != "Water the plants" {
				t.Errorf("record title = %q", task.Title)
			}
		}
	}
	if n != 1 {
		t.Fatalf("found %d records", n)
	}
}

func TestPlainAccountSendsTitles(t *testing.T) {
	srv, st := setup(t, false)
	ctx := context.Background()
	snap, _ := st.Load(ctx)
	if _, _, err := st.Create(ctx, snap, Draft{Title: "Buy bread"}); err != nil {
		t.Fatal(err)
	}
	if id, _ := srv.TaskByTitle("Buy bread"); id == "" {
		t.Fatal("task not created with its title")
	}
}

func projectID(t *testing.T, snap *Snapshot, name string) string {
	t.Helper()
	for id, p := range snap.Projects {
		if p.Name == name {
			return id
		}
	}
	t.Fatalf("no project %q", name)
	return ""
}

func findTask(snap *Snapshot, title string) api.Task {
	for _, t := range snap.Tasks {
		if t.Title == title {
			return t
		}
	}
	return api.Task{}
}

func TestMoveToProjectTakesSubtasks(t *testing.T) {
	srv, st := setup(t, false)
	ctx := context.Background()
	snap, _ := st.Load(ctx)
	work := projectID(t, snap, "Work")
	res, err := st.MoveToProject(ctx, snap, findTask(snap, "Plan the trip"), work)
	if err != nil || res.Subtasks != 1 || res.Detached {
		t.Fatalf("move: %+v, %v", res, err)
	}
	for _, title := range []string{"Plan the trip", "Book flights"} {
		if _, raw := srv.TaskByTitle(title); raw["project_id"] != work {
			t.Errorf("%s in %v", title, raw["project_id"])
		}
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	home := projectID(t, snap, "Home")
	if _, raw := srv.TaskByTitle("Book flights"); raw["project_id"] != home {
		t.Errorf("undo left the subtask in %v", raw["project_id"])
	}
}

func TestMoveSubtaskAloneDetaches(t *testing.T) {
	srv, st := setup(t, false)
	ctx := context.Background()
	snap, _ := st.Load(ctx)
	res, err := st.MoveToProject(ctx, snap, findTask(snap, "Book flights"), "")
	if err != nil || !res.Detached {
		t.Fatalf("move: %+v, %v", res, err)
	}
	_, raw := srv.TaskByTitle("Book flights")
	if raw["parent_id"] != nil || raw["project_id"] != nil {
		t.Fatalf("got %+v", raw)
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, raw = srv.TaskByTitle("Book flights"); raw["parent_id"] == nil {
		t.Fatal("undo did not reattach the subtask")
	}
}

func TestMoveIntoSharedProjectWritesPlaintext(t *testing.T) {
	srv, st := setup(t, true)
	ctx := context.Background()
	snap, _ := st.Load(ctx)
	family := projectID(t, snap, "Family")
	email := findTask(snap, "Email Sam about the offsite")
	res, err := st.MoveToProject(ctx, snap, email, family)
	if err != nil {
		t.Fatal(err)
	}
	raw := srv.Task(email.ID)
	if raw["title"] != "Email Sam about the offsite" || raw["description"] != "Dates, budget and who is presenting." {
		t.Fatalf("shared project content not plaintext: %v / %v", raw["title"], raw["description"])
	}
	// Moving back out (here via undo) encrypts it again.
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	raw = srv.Task(email.ID)
	if !e2ee.IsCiphertext(raw["title"].(string)) || !e2ee.IsCiphertext(raw["description"].(string)) {
		t.Fatalf("content left in plaintext after moving back: %v", raw["title"])
	}
	// Between two of your own projects nothing is rewritten.
	before := len(srv.Writes)
	if _, err := st.MoveToProject(ctx, snap, email, projectID(t, snap, "Home")); err != nil {
		t.Fatal(err)
	}
	if w := srv.Writes[before]; strings.Contains(w, "title") {
		t.Errorf("rewrote content on a move between own projects: %s", w)
	}
}

func TestSetFocus(t *testing.T) {
	srv, st := setup(t, true)
	ctx := context.Background()
	rent, _ := srv.TaskByTitle("Pay rent")
	milk, _ := srv.TaskByTitle("Buy milk")
	done, _ := srv.TaskByTitle("Already done")
	day := time.Now().Format(time.DateOnly)
	if err := st.SetFocus(ctx, day, []string{milk, done, rent}); err != nil {
		t.Fatal(err)
	}
	if date, ids := srv.Focus(); date != day || ids != milk+","+done+","+rent {
		t.Fatalf("stored %q %q", date, ids)
	}
	snap, err := st.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Completed tasks drop out, the order stays; another day has no focus.
	if got := snap.FocusIDs(day); len(got) != 2 || got[0] != milk || got[1] != rent {
		t.Fatalf("FocusIDs = %v", got)
	}
	if got := snap.FocusIDs("2000-01-01"); got != nil {
		t.Fatalf("focus of another day = %v", got)
	}
	// Ids are not content: nothing about the tasks themselves was sent.
	for _, w := range srv.Writes {
		if strings.Contains(w, "Buy milk") || strings.Contains(w, "Pay rent") {
			t.Errorf("title sent: %s", w)
		}
	}
}

func TestSetFocusLosesToANewerWrite(t *testing.T) {
	srv, st := setup(t, false)
	day := time.Now().Format(time.DateOnly)
	srv.SetFocus(day, "theirs", time.Now().Add(time.Minute).UnixMilli())
	err := st.SetFocus(context.Background(), day, []string{"mine"})
	if !errors.Is(err, ErrFocusChanged) {
		t.Fatalf("err = %v, want ErrFocusChanged", err)
	}
}

func TestSetFocusNeedsAFullToken(t *testing.T) {
	_, st := setupWith(t, false, fakeserver.Options{Scope: "read"})
	err := st.SetFocus(context.Background(), "2026-12-02", []string{"x"})
	if err == nil || !strings.Contains(err.Error(), "Full access") {
		t.Fatalf("err = %v", err)
	}
}
