package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

const addUsage = `otclip add: add a task without opening otclip

Usage:
  otclip add "Call mom tomorrow 4pm p1 #Family"   one task, in quotes
  otclip add Buy milk                             plain words need no quotes
  some-command | otclip add                       one task for each line read

Put the task in quotes when it has a # or an @: most shells read those
themselves. The line is read as in otclip's quick-add: a date and time, p1
to p4, #project, @label, ~deep, +30m, every … (see the README). With no
date and no project the task goes to the Inbox.
`

// runAdd adds a task from the command line, or one for each line of the
// standard input.
func runAdd(cfgPath string, args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		fmt.Print(addUsage)
		return nil
	}
	lines, err := addLines(args, os.Stdin, term.IsTerminal(int(os.Stdin.Fd())))
	if err != nil {
		return err
	}
	s, err := openSession(cfgPath)
	if err != nil {
		return err
	}
	for _, w := range s.warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	return addTasks(s.st, lines, s.serverQuickAdd(), time.Now(), os.Stdout)
}

// addLines is what to add: the arguments as one line, or without any the
// lines of the input, when it isn't a terminal.
func addLines(args []string, in io.Reader, inIsTerminal bool) ([]string, error) {
	if line := strings.TrimSpace(strings.Join(args, " ")); line != "" && line != "-" {
		return []string{line}, nil
	}
	if inIsTerminal {
		return nil, errors.New("nothing to add: say what the task is, as in `otclip add Buy milk tomorrow`")
	}
	var lines []string
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading the tasks to add: %w", err)
	}
	if len(lines) == 0 {
		return nil, errors.New("nothing to add: the input was empty")
	}
	return lines, nil
}

// addTasks creates a task for each line and says where each went. It goes
// on after a failure and reports how many failed.
func addTasks(st *store.Store, lines []string, server bool, now time.Time, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	snap, err := st.Load(ctx)
	if err != nil {
		return fmt.Errorf("loading your projects and labels: %w", err)
	}
	failed := 0
	for _, line := range lines {
		draft, notes := parseAdd(ctx, st, snap, line, server, now)
		t, warnings, err := st.Create(ctx, snap, draft)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "otclip: “%s” was not added: %v\n", line, err)
			continue
		}
		msg := "Added “" + t.Title + "” · " + whereAdded(snap, draft, now)
		if notes = append(notes, warnings...); len(notes) > 0 {
			msg += " (" + strings.Join(notes, "; ") + ")"
		}
		fmt.Fprintln(out, msg)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d not added", failed, len(lines))
	}
	return nil
}

// parseAdd reads a quick-add line: with the server's parser when server is
// set, falling back to the built-in one, which never sends the line.
func parseAdd(ctx context.Context, st *store.Store, snap *store.Snapshot, line string, server bool, now time.Time) (store.Draft, []string) {
	var draft store.Draft
	var notes []string
	parsed := false
	if server {
		if res, err := st.API.ParseQuickAdd(ctx, line, now); err == nil {
			draft, parsed = store.Draft{Title: res.Title, Fields: res.Fields}, true
		} else {
			notes = append(notes, "read on this machine: the server's parser didn't answer")
		}
	}
	if !parsed {
		r := quickadd.Parse(line, now, snap.ProjectNames, snap.LabelNames)
		draft = store.Draft{Title: r.Title, Fields: r.Fields}
	}
	if strings.TrimSpace(draft.Title) == "" {
		draft.Title = line // a line that is all date or labels is its own title
	}
	return draft, notes
}

// whereAdded says where a new task is now listed: its day and time, its
// project, or the Inbox.
func whereAdded(snap *store.Snapshot, d store.Draft, now time.Time) string {
	f := d.Fields
	var parts []string
	if f.Due != nil && f.Due.Date != "" {
		when := agenda.DayTitle(f.Due.Date, now)
		if f.Due.Time != "" {
			when += " at " + f.Due.Time
		}
		parts = append(parts, when)
	}
	if f.ProjectID != nil && *f.ProjectID != "" {
		if p, ok := snap.Projects[*f.ProjectID]; ok && p.Name != "" {
			parts = append(parts, "#"+p.Name)
		}
	}
	if len(parts) == 0 {
		return "the Inbox"
	}
	return strings.Join(parts, " · ")
}
