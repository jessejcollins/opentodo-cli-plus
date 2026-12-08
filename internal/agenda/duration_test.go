package agenda

import "testing"

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]int{
		"30": 30, "30m": 30, "45min": 45, "45 mins": 45, "5 minutes": 5, "1 minute": 1,
		"2h": 120, "2 hours": 120, "1hr": 60, "1h30": 90, "1h30m": 90, "1h 30m": 90, "1H30": 90,
		"1.5h": 90, "1,5h": 90, ".5h": 30, "0.25h": 15,
		"1:30": 90, "0:45": 45,
		"+30m": 30, "+1h30": 90, "+90": 90,
		"168h": 10080, "10081": 10081, // the caller sets the limit
	} {
		if got, ok := ParseDuration(in); !ok || got != want {
			t.Errorf("ParseDuration(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "0", "0m", "0h", "soon", "h", "m", "1d", "-30", "1h90x", "1:75", "30mh", "1.5", "1.5m", "tomorrow", "p1"} {
		if got, ok := ParseDuration(in); ok {
			t.Errorf("ParseDuration(%q) = %d, want none", in, got)
		}
	}
}
