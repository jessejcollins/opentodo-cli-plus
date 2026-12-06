package agenda

import (
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// ShiftDate moves date (YYYY-MM-DD) by as many days as there are from from to
// to, as OpenTodo moves a series' deadline and start with its due date. A date
// it can't read is returned unchanged.
func ShiftDate(date, from, to string) string {
	d, err1 := time.Parse(time.DateOnly, date)
	f, err2 := time.Parse(time.DateOnly, from)
	t, err3 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || err3 != nil {
		return date
	}
	days := int(t.Sub(f) / (24 * time.Hour)) // dates parse as UTC: whole days
	return d.AddDate(0, 0, days).Format(time.DateOnly)
}

// SeriesDateTaken says why series can't be moved to date: its occurrence there
// is "done", "skipped" or "moved" (an open record of its own), or "" when the
// date is free. OpenTodo refuses such a move, since the series would only move
// straight on again. Rules counted from completion have no fixed dates, so
// nothing is taken.
func SeriesDateTaken(tasks []api.Task, series api.Task, date string) string {
	if !series.IsSeries() || strings.HasSuffix(*series.Recurrence, "after completion") {
		return ""
	}
	if series.Due != nil && series.Due.Date == date {
		return ""
	}
	for _, t := range tasks {
		if !t.IsOccurrenceRecord() || *t.SeriesID != series.ID || t.DeletedAt != nil ||
			t.OccurrenceDate == nil || *t.OccurrenceDate != date {
			continue
		}
		switch {
		case t.Skipped:
			return "skipped"
		case t.CompletedAt != nil:
			return "done"
		default:
			return "moved"
		}
	}
	return ""
}
