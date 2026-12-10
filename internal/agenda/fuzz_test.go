package agenda

import (
	"testing"
	"time"
)

// FuzzParseWhen checks that nothing typed into m, d or e crashes the parsers,
// and that a date they return is a real one.
func FuzzParseWhen(f *testing.F) {
	for _, s := range []string{"tomorrow 12pm", "fri at 9:30", "+3", "12-24", "2-29", "no time", "4 pm", "next fri", "1h30", "2026-12-24"} {
		f.Add(s)
	}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, s string) {
		if w, ok := ParseWhen(s, now); ok && w.Date != "" {
			if _, err := time.Parse(time.DateOnly, w.Date); err != nil {
				t.Fatalf("ParseWhen(%q).Date = %q", s, w.Date)
			}
		}
		ParseDuration(s)
	})
}
