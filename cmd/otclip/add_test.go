package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestAddLines(t *testing.T) {
	got, err := addLines([]string{"Call", "mom", "tomorrow"}, strings.NewReader("ignored\n"), false)
	if err != nil || len(got) != 1 || got[0] != "Call mom tomorrow" {
		t.Errorf("arguments: %q, %v", got, err)
	}
	// Without arguments, or with "-", the input's lines; blank ones are skipped.
	for _, args := range [][]string{nil, {"-"}} {
		got, err = addLines(args, strings.NewReader("Buy milk\n\n  Water the plants  \r\nLast one"), false)
		if err != nil || strings.Join(got, "|") != "Buy milk|Water the plants|Last one" {
			t.Errorf("%v: %q, %v", args, got, err)
		}
	}
	if _, err := addLines(nil, strings.NewReader(""), true); err == nil || !strings.Contains(err.Error(), "otclip add Buy milk") {
		t.Errorf("nothing on a terminal: %v", err)
	}
	if _, err := addLines(nil, strings.NewReader("\n \n"), false); err == nil {
		t.Error("empty input was accepted")
	}
}

func TestAddTasks(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		srv, st := fakeStore(t, encrypted)
		var out bytes.Buffer
		lines := []string{"Call mom tomorrow 4pm p1 #Home @errands", "Look into a standing desk", "Water the garden today", "Staff meeting every friday 8am"}
		if err := addTasks(st, lines, false, testNow, &out); err != nil {
			t.Fatalf("encrypted=%v: %v", encrypted, err)
		}
		for _, want := range []string{
			"Added “Call mom” · Tomorrow · Thu Dec 3 at 16:00 · #Home",
			"Added “Look into a standing desk” · the Inbox",
			"Added “Water the garden” · Today · Wed Dec 2",
			"Added “Staff meeting” · Fri Dec 4 at 08:00",
		} {
			if !strings.Contains(out.String(), want+"\n") {
				t.Errorf("encrypted=%v: output lacks %q:\n%s", encrypted, want, out.String())
			}
		}
		_, mom := srv.TaskByTitle("Call mom")
		due, _ := mom["due"].(map[string]any)
		if mom == nil || due["date"] != "2026-12-03" || due["time"] != "16:00" || mom["priority"] != float64(1) ||
			mom["project_id"] == nil || len(mom["labels"].([]any)) != 1 {
			t.Errorf("encrypted=%v: created %+v", encrypted, mom)
		}
		if _, desk := srv.TaskByTitle("Look into a standing desk"); desk == nil || desk["due"] != nil || desk["project_id"] != nil {
			t.Errorf("encrypted=%v: the undated task: %+v", encrypted, desk)
		}
		if encrypted {
			for _, w := range srv.Writes {
				if strings.Contains(w, "Call mom") || strings.Contains(w, "standing desk") || strings.Contains(w, "garden") {
					t.Errorf("plaintext title sent: %s", w)
				}
			}
		}
	}
}
