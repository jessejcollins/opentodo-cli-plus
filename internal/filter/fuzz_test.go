package filter

import (
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// FuzzParse checks that no query, however malformed, crashes the parser or
// the matcher: a saved view's query comes from the server.
func FuzzParse(f *testing.F) {
	for _, q := range []string{
		"", "today", "@errands & #Work", "(p1 | p2) & !@waiting", `search: "milk"`,
		"due before: +3 days", "energy: low & today", "assigned: me", "this week",
		"#Work/Client A", "/Section", "(((", `"unterminated`, "& |", "!",
	} {
		f.Add(q)
	}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	p := "p1"
	task := api.Task{ID: "t1", Title: "Buy milk", ProjectID: &p, Labels: []string{"l1"}, Priority: 1,
		Due: &api.Due{Date: "2026-12-02", Time: "09:30"}}
	f.Fuzz(func(t *testing.T, query string) {
		q, err := Parse(query)
		if err != nil {
			return
		}
		m := q.Bind(&Env{Now: now})
		m.Match(task, false)
		m.Match(task, true)
	})
}
