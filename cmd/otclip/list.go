package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

const listUsage = `otclip today, otclip inbox, otclip upcoming: print a list and end

Usage:
  otclip today [--json]      today's focus, overdue, today and this evening
  otclip inbox [--json]      the tasks with no project and no date yet
  otclip upcoming [--json]   the days ahead (upcoming_days in the config)

They print what otclip's own lists show, as text: one task on each line
under its group, subtasks indented under their parent. --json prints the
same tasks as a JSON array, for scripts.
`

// runList prints one of otclip's lists: "today", "inbox" or "upcoming".
func runList(cfgPath, list string, args []string) error {
	fs := flag.NewFlagSet("otclip "+list, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, listUsage) }
	asJSON := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("otclip %s takes no %q: see `otclip %s --help`", list, fs.Arg(0), list)
	}
	s, err := openSession(cfgPath)
	if err != nil {
		return err
	}
	for _, w := range s.warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	snap, err := s.st.Load(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	groups := listGroups(snap, list, now, s.cfg.UpcomingDays)
	if *asJSON {
		return printJSON(os.Stdout, snap, groups)
	}
	printList(os.Stdout, snap, list, groups, now)
	return nil
}

// listGroups is a list as otclip's interface builds it. Upcoming is its own
// days only: today's focus, which heads it on screen, belongs to today.
func listGroups(snap *store.Snapshot, list string, now time.Time, upcomingDays int) []agenda.Group {
	tasks := agenda.WithoutKept(snap.Tasks)
	switch list {
	case "inbox":
		return agenda.InboxGroups(tasks, snap.Sections)
	case "upcoming":
		return agenda.Upcoming(tasks, now, upcomingDays, nil)
	}
	return agenda.Today(tasks, now, snap.FocusIDs(now.Format(time.DateOnly)))
}

// printList writes the groups as text: a title with its count, then a task
// on each line with what its row shows in otclip.
func printList(out io.Writer, snap *store.Snapshot, list string, groups []agenda.Group, now time.Time) {
	total := 0
	for _, g := range groups {
		total += len(g.Tasks)
	}
	if total == 0 {
		fmt.Fprintln(out, map[string]string{"inbox": "Nothing in the Inbox.", "upcoming": "Nothing coming up.",
			"today": "Nothing due today."}[list])
		return
	}
	first := true
	for _, g := range groups {
		if len(g.Tasks) == 0 {
			continue
		}
		if !first {
			fmt.Fprintln(out)
		}
		first = false
		fmt.Fprintf(out, "%s  %d\n", g.Title, len(g.Tasks))
		tasks, depth := agenda.Nest(g.Tasks)
		for i, t := range tasks {
			fmt.Fprintf(out, "  %s○ %s\n", strings.Repeat("  ", min(depth[i], 4)), taskLine(snap, g, t, now))
		}
	}
}

// taskLine is a task on one line: its title, then when, where and what, as
// far as the group's title doesn't already say it.
func taskLine(snap *store.Snapshot, g agenda.Group, t api.Task, now time.Time) string {
	parts := []string{t.Title}
	today := now.Format(time.DateOnly)
	if t.Due != nil && t.Due.Date != "" {
		var when []string
		// A day's group names the day; elsewhere the task says its own.
		if t.Due.Date != g.Key && !(t.Due.Date == today && (g.Key == "evening" || g.Key == agenda.FocusKey)) {
			when = append(when, shortDay(t.Due.Date, now))
		}
		if t.Due.Time != "" {
			when = append(when, t.Due.Time)
		}
		if len(when) > 0 {
			parts = append(parts, strings.Join(when, " "))
		}
	}
	if t.IsSeries() {
		parts = append(parts, "↻")
	}
	if t.ProjectID != nil {
		if p, ok := snap.Projects[*t.ProjectID]; ok && p.Name != "" {
			parts = append(parts, "#"+p.Name)
		}
	}
	for _, id := range t.Labels {
		if l, ok := snap.Labels[id]; ok {
			parts = append(parts, "@"+l.Name)
		}
	}
	if t.Priority >= 1 && t.Priority <= 3 {
		parts = append(parts, fmt.Sprintf("p%d", t.Priority))
	}
	if t.Deadline != nil && *t.Deadline != "" {
		parts = append(parts, "⚑ due "+shortDay(*t.Deadline, now))
	}
	if t.Estimate != nil && *t.Estimate > 0 {
		parts = append(parts, "◷ "+minutesText(*t.Estimate))
	}
	if t.Energy != nil && *t.Energy != "" {
		parts = append(parts, "↯ "+*t.Energy)
	}
	if t.Evening && g.Key != "evening" {
		parts = append(parts, "☾ evening")
	}
	return strings.Join(parts, "  ")
}

// listedTask is a task in --json: names instead of ids where a script
// would want them, and the group it is listed in.
type listedTask struct {
	Group      string   `json:"group"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Due        string   `json:"due"`
	Time       string   `json:"time"`
	Deadline   string   `json:"deadline"`
	Project    string   `json:"project"`
	Labels     []string `json:"labels"`
	Priority   int      `json:"priority"`
	Estimate   int      `json:"estimate_minutes"`
	Energy     string   `json:"energy"`
	Recurrence string   `json:"recurrence"`
	ParentID   string   `json:"parent_id"`
	Evening    bool     `json:"evening"`
}

func printJSON(out io.Writer, snap *store.Snapshot, groups []agenda.Group) error {
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	listed := []listedTask{}
	for _, g := range groups {
		tasks, _ := agenda.Nest(g.Tasks)
		for _, t := range tasks {
			lt := listedTask{Group: g.Title, ID: t.ID, Title: t.Title, Deadline: str(t.Deadline), Labels: []string{},
				Priority: t.Priority, Energy: str(t.Energy), Recurrence: str(t.Recurrence), ParentID: str(t.ParentID), Evening: t.Evening}
			if t.Due != nil {
				lt.Due, lt.Time = t.Due.Date, t.Due.Time
			}
			if t.ProjectID != nil {
				lt.Project = snap.Projects[*t.ProjectID].Name
			}
			for _, id := range t.Labels {
				if l, ok := snap.Labels[id]; ok {
					lt.Labels = append(lt.Labels, l.Name)
				}
			}
			if t.Estimate != nil {
				lt.Estimate = *t.Estimate
			}
			listed = append(listed, lt)
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(listed)
}

// shortDay names a date next to today: "today", "tomorrow", "Dec 4".
func shortDay(date string, now time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, date, now.Location())
	if err != nil {
		return date
	}
	switch agenda.DaysBetween(now, d) {
	case 0:
		return "today"
	case -1:
		return "yesterday"
	case 1:
		return "tomorrow"
	}
	if d.Year() != now.Year() {
		return d.Format("Jan 2 2006")
	}
	return d.Format("Jan 2")
}

// minutesText writes a length of time: 45m, 2h, 1h30m.
func minutesText(n int) string {
	switch {
	case n < 60:
		return fmt.Sprintf("%dm", n)
	case n%60 == 0:
		return fmt.Sprintf("%dh", n/60)
	}
	return fmt.Sprintf("%dh%02dm", n/60, n%60)
}
