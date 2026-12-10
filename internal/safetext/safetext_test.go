package safetext

import "testing"

func TestText(t *testing.T) {
	cases := map[string]string{
		"Buy milk":                          "Buy milk",
		"Pay \x1b[31mrent\x1b[0m":           "Pay [31mrent[0m",
		"clip\x1b]52;c;ZXZpbA==\x07":        "clip]52;c;ZXZpbA==",
		"title\x1b]0;pwned\x1b\\":           "title]0;pwned\\",
		"c1 \u009b31m csi":                  "c1 31m csi",
		"line one\r\nline two\rthree\tfour": "line one\nline two\nthree\tfour",
		"bell\a back\b del\x7f nul\x00":     "bell back del nul",
		"evil ‮gnp.exe":                     "evil gnp.exe",
		"Café ☾ 日本 ✓":                       "Café ☾ 日本 ✓",
	}
	for in, want := range cases {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLine(t *testing.T) {
	if got := Line("two\nlines\tand\r\na tab \x1b[2J"); got != "two lines and a tab [2J" {
		t.Errorf("Line = %q", got)
	}
}

func TestUnchangedTextIsNotCopied(t *testing.T) {
	s := "nothing to clean"
	if got := Text(s); got != s {
		t.Errorf("Text(%q) = %q", s, got)
	}
}
