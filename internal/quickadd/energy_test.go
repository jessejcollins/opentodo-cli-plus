package quickadd

import "testing"

func TestParseEnergyWord(t *testing.T) {
	for word, want := range map[string]string{
		"~deep": "deep", "~DEEP": "deep", "~dee": "deep", "~d": "deep",
		"~medium": "medium", "~Med": "medium", "~m;": "medium",
		"~low": "low", "~l,": "low",
		"~minimal": "minimal", "~Min": "minimal", "~mi": "minimal", "~minimals": "",
		"~": "", "~,": "", "~deeper": "", "~x": "", "~eep": "", "~~d": "", "~6": "", "deep": "", "d~": "", "": "",
	} {
		if got := parseEnergy(word); got != want {
			t.Errorf("parseEnergy(%q) = %q, want %q", word, got, want)
		}
	}
}
