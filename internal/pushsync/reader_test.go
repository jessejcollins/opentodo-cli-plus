package pushsync

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func openReader(t *testing.T, srv *fakeserver.Server, path string) *Reader {
	t.Helper()
	c, err := api.New(srv.URL, fakeserver.Token, "test")
	if err != nil {
		t.Fatal(err)
	}
	r, err := OpenReader(c, path, srv.URL, "user_prefs", "me", []string{"focus_run", "focus_mode"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReaderFollowsItsFields(t *testing.T) {
	srv, ctx := fake(t), context.Background()
	srv.PageOps = 3
	for i := range 10 {
		srv.WriteAs("phone", "time_entry", fmt.Sprint("e", i), "task_id", "private", int64(100+i))
	}
	srv.WriteAs("phone", "user_prefs", "me", "focus_mode", "flowtime", 200)
	srv.WriteAs("phone", "user_prefs", "me", "focus_mode", "pomodoro", 150) // late, and older

	path := filepath.Join(t.TempDir(), "r.json")
	r := openReader(t, srv, path)
	if r.Copied() {
		t.Error("nothing was read yet")
	}
	if err := r.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if v := r.Value("focus_mode"); string(v.JSON) != `"flowtime"` || v.Device != "phone" || !r.Copied() {
		t.Errorf("read %s from %s, copied %v", v.JSON, v.Device, r.Copied())
	}
	// The next one, from the file, goes on from there.
	if err := r.SetLocal("length", 40); err != nil {
		t.Fatal(err)
	}
	r = openReader(t, srv, path)
	if r.st.Cursor != 12 || r.Local("length") != 40 || string(r.Value("focus_mode").JSON) != `"flowtime"` {
		t.Fatalf("reopened at %d: %+v", r.st.Cursor, r.st)
	}
	srv.WriteAs("phone", "user_prefs", "me", "focus_mode", "countdown", 300)
	if err := r.Pull(ctx); err != nil || string(r.Value("focus_mode").JSON) != `"countdown"` {
		t.Errorf("then %s, %v", r.Value("focus_mode").JSON, err)
	}
	// It sees what this installation writes, as another otclip here would.
	d := open(t, srv, filepath.Join(t.TempDir(), "d.json"))
	if err := d.Write(ctx, "user_prefs", "me", map[string]any{"focus_mode": "pomodoro"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Pull(ctx); err != nil || string(r.Value("focus_mode").JSON) != `"pomodoro"` {
		t.Errorf("own write reads as %s, %v", r.Value("focus_mode").JSON, err)
	}
}

func TestReaderAnswersWhileItReads(t *testing.T) {
	srv := fake(t)
	srv.PageOps = 2
	for i := range 8 {
		srv.WriteAs("phone", "time_entry", fmt.Sprint("e", i), "task_id", "private", int64(100+i))
	}
	atGate, gate := make(chan bool, 9), make(chan bool)
	srv.BeforePull = func() { atGate <- true; <-gate }
	r := openReader(t, srv, filepath.Join(t.TempDir(), "r.json"))
	if _, ok := r.Progress(); ok || r.Started() {
		t.Error("it hasn't begun")
	}
	done := make(chan error)
	go func() { done <- r.Pull(context.Background()) }()
	<-atGate
	gate <- true
	<-atGate // the first page is in, and the second doesn't come

	answered := make(chan bool)
	go func() {
		part, ok := r.Progress()
		if !ok || part != 0.25 || r.Copied() || !r.Started() || r.Local("length") != 0 || r.Value("focus_mode").JSON != nil {
			t.Errorf("after 2 of 8: %v %v", part, ok)
		}
		r.Apply(nil)
		answered <- true
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the reader doesn't answer until all of it is read")
	}
	close(gate)
	if err := <-done; err != nil || !r.Copied() {
		t.Errorf("read all: %v, %v", r.Copied(), err)
	}
}

func TestReaderStartsOverAfterARestore(t *testing.T) {
	srv := fake(t)
	srv.WriteAs("phone", "user_prefs", "me", "focus_mode", "flowtime", 200)
	r := openReader(t, srv, filepath.Join(t.TempDir(), "r.json"))
	r.st.Generation, r.st.Cursor, r.st.Copied = "before", 99, true
	r.st.Fields = map[string]Value{"focus_run": {JSON: []byte(`"old"`), TS: 900}}
	if err := r.Pull(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.Value("focus_run").JSON != nil || string(r.Value("focus_mode").JSON) != `"flowtime"` {
		t.Errorf("after a restore: %+v", r.st)
	}
}

func TestWriteAllSaysWhatWasRefused(t *testing.T) {
	srv := fake(t)
	srv.RefuseEntries(true)
	d := open(t, srv, filepath.Join(t.TempDir(), "d.json"))
	d.Seen(d.Now() + 60_000)
	ops, err := d.WriteAll(context.Background(), []Change{
		{Entity: "time_entry", ID: "e1", Fields: map[string]any{"task_id": "a"}},
		{Entity: "user_prefs", ID: "me", Fields: map[string]any{"focus_mode": "flowtime"}},
	})
	var refused RefusedError
	if !errors.As(err, &refused) || len(refused) != 1 || refused[0].Entity != "time_entry" || refused[0].Reason != "forbidden" {
		t.Errorf("refused: %v", err)
	}
	if len(ops) != 1 || ops[0].Field != "focus_mode" || srv.Pref("focus_mode") != "flowtime" {
		t.Errorf("wrote %+v", ops)
	}
	if ops[0].TS <= d.now()+50_000 {
		t.Error("the write is stamped before what was seen")
	}
}
