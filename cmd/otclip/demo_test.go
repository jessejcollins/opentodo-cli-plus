package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

func TestParseDemoFlags(t *testing.T) {
	o, err := parseDemoFlags([]string{"--theme", "nord", "--date", "2026-12-06", "--encrypted"})
	if err != nil {
		t.Fatal(err)
	}
	if o.theme != "nord" || !o.encrypted || o.date.Format("2006-01-02 15:04") != "2026-12-06 10:00" {
		t.Errorf("parsed %+v", o)
	}
	if o, err := parseDemoFlags(nil); err != nil || o.theme != "" || o.encrypted || !o.date.IsZero() {
		t.Errorf("no flags: %+v, %v", o, err)
	}
	for _, bad := range [][]string{{"--date", "tomorrow"}, {"--date", "2026-02-31"}, {"extra"}, {"--nope"}} {
		if _, err := parseDemoFlags(bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}

func TestDemoAccountIsSelfContained(t *testing.T) {
	// A config that must not be read, and credentials that must not be used.
	cfgDir := t.TempDir()
	t.Setenv("OTCLIP_CONFIG", filepath.Join(cfgDir, "config.toml"))
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("OPENTODO_SERVER", "https://todo.example.com")
	t.Setenv("OPENTODO_TOKEN", "ot_not_used")
	t.Setenv("TMPDIR", t.TempDir())

	day := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	for _, encrypted := range []bool{false, true} {
		d, err := newDemo(demoOptions{date: day, encrypted: encrypted, theme: "nord"})
		if err != nil {
			t.Fatal(err)
		}
		if d.opt.ServerHost != "demo" || d.opt.CheckUpdate != nil || d.opt.SaveSetting != nil || d.opt.Theme != "nord" {
			t.Errorf("encrypted=%v: options %+v", encrypted, d.opt)
		}
		if d.opt.Store.Encrypted() != encrypted || !d.opt.Now().Equal(day) {
			t.Errorf("encrypted=%v: store encrypted %v, now %v", encrypted, d.opt.Store.Encrypted(), d.opt.Now())
		}
		snap, err := d.opt.Store.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		// Something in every list, readable.
		tasks := agenda.WithoutKept(snap.Tasks)
		count := func(gs []agenda.Group) (n int) {
			for _, g := range gs {
				n += len(g.Tasks)
			}
			return n
		}
		focus := snap.FocusIDs(day.Format(time.DateOnly))
		if in, to, up := count(agenda.InboxGroups(tasks, snap.Sections)), count(agenda.Today(tasks, day, focus)), count(agenda.Upcoming(tasks, day, 14, nil)); in < 3 || to < 8 || up < 6 || len(focus) != 2 {
			t.Errorf("encrypted=%v: %d in the Inbox, %d today, %d upcoming, focus %v", encrypted, in, to, up, focus)
		}
		for _, task := range snap.Tasks {
			if strings.HasPrefix(task.Title, "enc:") || task.Title == "" {
				t.Errorf("encrypted=%v: unreadable title %q", encrypted, task.Title)
			}
		}
		if len(snap.Views) < 3 || len(snap.Projects) < 3 {
			t.Errorf("encrypted=%v: %d views, %d projects", encrypted, len(snap.Views), len(snap.Projects))
		}
		d.close()
	}
	// Nothing was written where otclip keeps its own things, and the
	// demo's folder is gone.
	for _, dir := range []string{cfgDir, os.Getenv("TMPDIR")} {
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s holds %v after the demo", dir, left)
		}
	}
}
