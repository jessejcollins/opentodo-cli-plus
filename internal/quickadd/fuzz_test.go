package quickadd

import (
	"strings"
	"testing"
)

// FuzzParse checks that no typed line crashes the parser, and that the title
// never keeps the marker of a quoted word.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"Call mom tomorrow 4pm p1 #Family @phone every week", `Watch "Next Friday" tomorrow`,
		"Pack #trav ~d +30", "Scan #Home/Docs by fri", `"`, `""`, "#/", "~", "+", "tonight at 8pm",
	} {
		f.Add(s)
	}
	projects := []Name{{ID: "p1", Name: "Home"}, {ID: "p2", Name: "Docs", ParentID: "p1"}, {ID: "p3", Name: "Loop", ParentID: "p3"}}
	f.Fuzz(func(t *testing.T, line string) {
		r := Parse(line, now, projects, labels)
		if strings.Contains(r.Title, quoted) {
			t.Fatalf("Parse(%q).Title = %q keeps the quote marker", line, r.Title)
		}
	})
}
