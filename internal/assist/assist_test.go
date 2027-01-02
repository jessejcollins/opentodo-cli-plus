package assist

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

func ptr[T any](v T) *T { return &v }

func testInput() Input {
	return Input{
		Prompt: "fill my afternoon", List: "Today",
		Now: time.Date(2026, 12, 2, 9, 30, 0, 0, time.Local),
		Tasks: []api.Task{
			{ID: "id-none", Title: "Read a book", Description: "SECRET NOTES", Priority: 4},
			{ID: "id-rep", Title: "Stretch", Recurrence: ptr("every day"), Due: &api.Due{Date: "2026-12-02", Time: "13:00"}, Estimate: ptr(15)},
			{ID: "id-old", Title: "Pay <rent>", Due: &api.Due{Date: "2026-12-01"}, ProjectID: ptr("p1"), Labels: []string{"l1"}, Priority: 1},
			{ID: "id-sub", Title: "Find the form", ParentID: ptr("id-old"), AssigneeID: ptr("someone")},
			{ID: "id-done", Title: "Done already", CompletedAt: ptr(int64(1))},
		},
		Projects: map[string]api.Project{"p1": {ID: "p1", Name: "Home"}, "p2": {ID: "p2", Name: "Twice"}, "p3": {ID: "p3", Name: "twice"}},
		Labels:   map[string]api.Label{"l1": {ID: "l1", Name: "errands"}},
		Focus:    map[string]bool{"id-old": true},
		Me:       "me",
	}
}

func TestBuild(t *testing.T) {
	r := Build(testInput())
	for _, want := range []string{
		"now: Wednesday 2026-12-02 09:30",
		`{"id":"t1","title":"Pay <rent>","date":"2026-12-01","overdue":true,"priority":1,"focus":true,"project":"Home","labels":["errands"]}`,
		`{"id":"t2","title":"Stretch","date":"2026-12-02","time":"13:00","repeats":"every day","minutes":15}`,
		`"subtask_of":"t1","assigned_to_someone_else":true`,
		"the request:\nfill my afternoon\n",
	} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("the request lacks %s:\n%s", want, r.Text)
		}
	}
	for _, never := range []string{"SECRET NOTES", "Done already", "id-"} {
		if strings.Contains(r.Text, never) {
			t.Errorf("the request has %q:\n%s", never, r.Text)
		}
	}
	if r.Sent != 4 || r.LeftOut != 0 {
		t.Errorf("sent %d, left out %d", r.Sent, r.LeftOut)
	}

	in := testInput()
	for range MaxTasks {
		in.Tasks = append(in.Tasks, api.Task{ID: "x", Title: "More"})
	}
	if r := Build(in); r.Sent != MaxTasks || r.LeftOut != 4 {
		t.Errorf("of many: sent %d, left out %d", r.Sent, r.LeftOut)
	}
}

func TestRead(t *testing.T) {
	r := Build(testInput())
	p, err := r.Read([]byte(`{"summary":"Two  things.\nDone.","changes":[
		{"id":"t1","due_date":"2026-12-02","due_time":"14:00","project":"inbox","add_labels":["@Errands"],"reason":"fits"},
		{"id":"t2","due_time":"none","minutes":0,"energy":"none"},
		{"id":"t1","priority":2},
		{"id":"t9","priority":2},
		{"id":"t3","due_time":"25:00"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary != "Two things. Done." || len(p.Changes) != 2 || len(p.Dropped) != 3 {
		t.Fatalf("plan %+v", p)
	}
	c := p.Changes[0]
	if c.TaskID != "id-old" || *c.Date != "2026-12-02" || *c.Time != "14:00" || *c.Project != "" || len(c.Add) != 1 || c.Add[0] != "l1" || c.Reason != "fits" {
		t.Errorf("first change %+v", c)
	}
	if c = p.Changes[1]; c.TaskID != "id-rep" || c.Date != nil || *c.Time != "" || *c.Minutes != 0 || *c.Energy != "" {
		t.Errorf("second change %+v", c)
	}

	if p, err = r.Read([]byte(`{"summary":"","changes":[{"id":"t1","energy":"minimal"}]}`)); err != nil || len(p.Changes) != 1 || *p.Changes[0].Energy != "minimal" {
		t.Errorf("minimal energy: %+v, %v", p, err)
	}

	// What can't be set drops the whole suggestion.
	for _, bad := range []string{
		`"due_date":"2026-02-30"`, `"due_date":"tomorrow"`, `"deadline":"soon"`, `"due_time":"1pm"`, `"priority":5`,
		`"minutes":-5`, `"energy":"huge"`, `"project":"Unknown"`, `"project":"Twice"`, `"add_labels":["new"]`, `"remove_labels":["new"]`,
	} {
		p, err := r.Read([]byte(`{"summary":"","changes":[{"id":"t1",` + bad + `}]}`))
		if err != nil || len(p.Changes) != 0 || len(p.Dropped) != 1 {
			t.Errorf("%s: %+v, %v", bad, p, err)
		}
	}
	if _, err := r.Read([]byte("Sure! Here is")); err == nil {
		t.Error("prose was read as a plan")
	}
}

// fakeClaude is a claude command that runs script.
func fakeClaude(t *testing.T, script string) Claude {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return Claude{command: path}
}

func TestClaude(t *testing.T) {
	t.Setenv("OPENTODO_TOKEN", "ot_secret")
	out := t.TempDir()
	t.Setenv("OUT", out)
	c := fakeClaude(t, `cat > "$OUT/stdin"; printf '%s\n' "$@" > "$OUT/args"; env > "$OUT/env"; ls -A > "$OUT/files"
echo '{"is_error":false,"result":"ok","structured_output":{"summary":"hi","changes":[]}}'`)
	got, err := c.Ask(context.Background(), Question{Instructions: "INSTRUCTIONS", Request: "MY TASKS", Schema: "{}", Model: "sonnet", Effort: "low"})
	if err != nil || string(got) != `{"summary":"hi","changes":[]}` {
		t.Fatalf("answer %s, %v", got, err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if read("stdin") != "MY TASKS" || strings.Contains(read("args"), "MY TASKS") {
		t.Error("the tasks must go through standard input only")
	}
	if args := read("args"); !strings.Contains(args, "--tools\n\n") || !strings.Contains(args, "--strict-mcp-config\n") || !strings.Contains(args, "--model\nsonnet\n") || !strings.Contains(args, "--effort\nlow\n") {
		t.Errorf("arguments:\n%s", args)
	}
	if strings.Contains(read("env"), "ot_secret") {
		t.Error("claude was given the OpenTodo token")
	}
	// Nothing chosen, nothing passed: Claude Code's own defaults.
	if args := strings.Join(c.args(Question{}), " "); strings.Contains(args, "--model") || strings.Contains(args, "--effort") {
		t.Errorf("arguments without a choice: %s", args)
	}
	if read("files") != "" {
		t.Errorf("claude ran in a folder with files: %s", read("files"))
	}
}

func TestClaudeFailures(t *testing.T) {
	for script, want := range map[string]string{
		`echo '{"is_error":true,"result":"Please run /login"}'; exit 1`: "Please run /login",
		`echo "error: unknown option '--restricted'" >&2; exit 1`:       "too old",
		`echo "boom" >&2; exit 3`:                                       "boom",
		`exit 3`:                                                        "exit status 3",
		`echo hello`:                                                    "no answer otclip can read",
	} {
		_, err := fakeClaude(t, "cat > /dev/null\n"+script).Ask(context.Background(), Question{Schema: "{}"})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", script, err, want)
		}
	}
	// With the ✗ before it, it fits a terminal of 80 columns.
	if err := (Claude{command: "otclip-no-such-command"}).Ready(); err != nil && len(err.Error()) > 70 {
		t.Errorf("too long for the bottom line: %q", err)
	}
	if err := (Claude{command: "otclip-no-such-command"}).Ready(); err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Errorf("a missing command: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := fakeClaude(t, "exec sleep 20").Ask(ctx, Question{Schema: "{}"})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("stopping it: %v after %s", err, time.Since(start))
	}
}
