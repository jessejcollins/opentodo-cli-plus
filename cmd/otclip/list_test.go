package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestPrintLists(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		_, st := fakeStore(t, encrypted)
		snap, err := st.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		print := func(list string) string {
			var out bytes.Buffer
			printList(&out, snap, list, listGroups(snap, list, testNow, 14), testNow)
			return out.String()
		}

		today := print("today")
		for _, want := range []string{
			"Overdue  1\n  ○ Pay rent  Nov 30  #Home  p1\n",
			"\nToday · Wed Dec 2  4\n  ○ Standup notes  09:30  ↻  #Work\n",
			"  ○ Email Sam about the offsite  #Work  p2  ⚑ due today\n",
			"  ○ Buy milk  @errands  ◷ 15m\n",
			"\nThis Evening  1\n  ○ Read chapter 3\n",
		} {
			if !strings.Contains(today, want) {
				t.Errorf("encrypted=%v: today lacks %q:\n%s", encrypted, want, today)
			}
		}
		for _, absent := range []string{"Already done", "Someday idea", "Dentist", "enc:"} {
			if strings.Contains(today, absent) {
				t.Errorf("encrypted=%v: today shows %q:\n%s", encrypted, absent, today)
			}
		}
		if got := print("inbox"); got != "Inbox  1\n  ○ Someday idea\n" {
			t.Errorf("encrypted=%v: inbox:\n%s", encrypted, got)
		}
		// Upcoming: a group for each day, subtasks under their parent.
		up := print("upcoming")
		for _, want := range []string{
			"Tomorrow · Thu Dec 3  1\n  ○ Dentist appointment  14:00  p3\n",
			"Sat Dec 12  2\n  ○ Plan the trip  #Home\n    ○ Book a hotel  #Home\n",
		} {
			if !strings.Contains(up, want) {
				t.Errorf("encrypted=%v: upcoming lacks %q:\n%s", encrypted, want, up)
			}
		}
		if strings.Contains(up, "Pay rent") || strings.Contains(up, "focus") {
			t.Errorf("encrypted=%v: upcoming shows today's tasks:\n%s", encrypted, up)
		}

		// --json: the same tasks, with names for ids.
		var out bytes.Buffer
		if err := printJSON(&out, snap, listGroups(snap, "today", testNow, 14)); err != nil {
			t.Fatal(err)
		}
		var listed []listedTask
		if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
			t.Fatalf("not JSON: %v\n%s", err, out.String())
		}
		if len(listed) != 6 {
			t.Fatalf("encrypted=%v: %d tasks in today's JSON", encrypted, len(listed))
		}
		first := listed[0]
		if first.Group != "Overdue" || first.Title != "Pay rent" || first.Due != "2026-11-30" || first.Project != "Home" ||
			first.Priority != 1 || first.ID == "" || first.Labels == nil {
			t.Errorf("encrypted=%v: first task %+v", encrypted, first)
		}
	}
}

func TestPrintAnEmptyList(t *testing.T) {
	_, st := fakeStore(t, false)
	snap, err := st.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	snap.Tasks = nil
	for list, want := range map[string]string{"today": "Nothing due today.\n", "inbox": "Nothing in the Inbox.\n", "upcoming": "Nothing coming up.\n"} {
		var out bytes.Buffer
		printList(&out, snap, list, listGroups(snap, list, testNow, 14), testNow)
		if out.String() != want {
			t.Errorf("%s: %q", list, out.String())
		}
	}
	var out bytes.Buffer
	if err := printJSON(&out, snap, listGroups(snap, "inbox", testNow, 14)); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Errorf("empty JSON: %q, %v", out.String(), err)
	}
}
