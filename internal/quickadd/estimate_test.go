package quickadd

import (
	"strings"
	"testing"
)

func TestParseEstimateWord(t *testing.T) {
	for word, want := range map[string]int{
		"+30": 30, "+30m": 30, "+30min": 30, "+30mins": 30, "+30minutes": 30, "+30MIN": 30, "+30;": 30,
		"+2h": 120, "+1.5h": 90, "+1,5h": 90, "+1,5h,": 90, "+0.33h": 20, "+1.999h": 120,
		"+1h30": 90, "+1h30m": 90, "+1h30min": 90, "+1H5": 65, "+1h05": 65, "+0h45": 45, "+1h59": 119,
		"45min": 45, "45mins": 45, "45Minutes,": 45, "2h": 120, "1.5h": 90, "1,5h": 90,

		// Without a plus, these could be anything.
		"30": 0, "30m": 0, "1h30": 0, "1h30m": 0,
		// Dates.
		"+3d": 0, "+2w": 0,
		// Not a length.
		"+": 0, "+h": 0, "+min": 0, "min": 0, "h": 0, "+1h60": 0, "+1h300": 0, "+1.5h30": 0, "+1.5": 0, "+1.5m": 0,
		"+.5h": 0, "+1.h": 0, "++30": 0, "-30": 0, "+-30": 0, "+30mg": 0, "+30 m": 0, "+1:30": 0, "+2hours": 0,

		// 1 minute to 7 days.
		"+0": 0, "+0h": 0, "+0h00": 0, "+0.001h": 0, "0min": 0, "+1": 1, "1min": 1,
		"+10080": 10080, "+10081": 0, "+168h": 10080, "+169h": 0, "+168h1": 0, "+167h59": 10079, "10081min": 0,
		"+" + strings.Repeat("9", 400):             0,
		strings.Repeat("9", 400) + "h":             0,
		strings.Repeat("9", 400) + ".5h":           0,
		"+18446744073709551646":                    0, // 30, if it overflowed
		"+1h" + strings.Repeat("0", 400) + "30":    0,
		"+" + strings.Repeat("0", 40) + "30":       30,
		"+0." + strings.Repeat("9", 400) + "h":     60,
		"+307445734561825860h30":                   0,
		"+" + strings.Repeat("9", 18) + "h59":      0,
		"+168." + strings.Repeat("0", 400) + "1h,": 10080,
	} {
		if got := parseEstimate(word); got != want {
			t.Errorf("parseEstimate(%.40q) = %d, want %d", word, got, want)
		}
	}
}

func TestParseSecondEstimateStays(t *testing.T) {
	r := Parse("Write +30 2h", now, nil, nil)
	if r.Fields.Estimate == nil || *r.Fields.Estimate != 30 || r.Title != "Write 2h" {
		t.Errorf("estimate %v, title %q", r.Fields.Estimate, r.Title)
	}
}
