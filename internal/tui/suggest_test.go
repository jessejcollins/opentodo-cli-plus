package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// suggested is the suggestion list under the add or edit line, by name.
func (h *harness) suggested() []string {
	_, sugs := h.model().suggestions()
	var out []string
	for _, s := range sugs {
		out = append(out, s.name)
	}
	return out
}

func TestSuggestProjects(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		h := newHarness(t, encrypted)
		h.key("q", "Call mom #")
		if got := strings.Join(h.suggested(), " "); got != "#Home #Work #Family" {
			t.Errorf("encrypted=%v: # suggests %q, want every project in order", encrypted, got)
		}
		h.key("w")
		if got := strings.Join(h.suggested(), " "); got != "#Work" {
			t.Errorf("encrypted=%v: #w suggests %q", encrypted, got)
		}
		if s := h.screen(); !strings.Contains(s, "┃ #Work") || !strings.Contains(s, "use it") {
			t.Errorf("encrypted=%v: no list or hint under the line:\n%s", encrypted, s)
		}
		h.key("tab")
		if got := h.model().input.Value(); got != "Call mom #Work " {
			t.Errorf("encrypted=%v: tab made %q", encrypted, got)
		}
		if len(h.suggested()) != 0 {
			t.Errorf("encrypted=%v: still suggesting after a space", encrypted)
		}
		h.key("tomorrow", "enter")
		if got := h.serverTask("Call mom"); got["project_id"] == nil {
			t.Errorf("encrypted=%v: not added to #Work: %v", encrypted, got)
		}
	}
}

func TestSuggestEnterPicksThenAdds(t *testing.T) {
	h := newHarness(t, false)
	h.key("q", "Water roses #ho")
	h.key("enter") // the word isn't complete: enter puts #Home in the line
	if got := h.model().input.Value(); got != "Water roses #Home " || h.model().mode != modeAdd {
		t.Fatalf("enter made %q in mode %v, want the project filled in", got, h.model().mode)
	}
	h.key("enter") // now it adds
	if got := h.serverTask("Water roses"); got["project_id"] == nil {
		t.Errorf("not added to #Home: %v", got)
	}
	// A word that already names it adds at once.
	h.key("q", "Fix the gate #home", "enter")
	if got := h.serverTask("Fix the gate"); got["project_id"] == nil {
		t.Errorf("enter on a complete #home didn't add the task: %v", got)
	}
}

func TestSuggestLabels(t *testing.T) {
	h := newHarness(t, true)
	h.key("q", "Ask Bob @wa")
	if got := strings.Join(h.suggested(), "|"); got != "@waiting for|@wa" {
		t.Errorf("@wa suggests %q, want the label, then a new one", got)
	}
	if !strings.Contains(h.screen(), "new label") {
		t.Errorf("the new label isn't marked:\n%s", h.screen())
	}
	h.key("enter")
	if got := h.model().input.Value(); got != "Ask Bob @waiting-for " {
		t.Fatalf("enter made %q", got)
	}
	h.key("enter")
	if got := h.labelsOf("Ask Bob"); got != "waiting for" {
		t.Errorf("labels %q, want waiting for", got)
	}

	// Down to the new label: tab keeps it as typed.
	h.key("q", "Call Ann @wa")
	h.key("ctrl+n", "tab")
	if got := h.model().input.Value(); got != "Call Ann @wa " {
		t.Fatalf("picking the new label made %q", got)
	}
	// Labels that contain the text come after those that start with it.
	h.key("@r")
	if got := strings.Join(h.suggested(), "|"); got != "@errands|@waiting for|@r" {
		t.Errorf("@r suggests %q", got)
	}
}

func TestSuggestEnergy(t *testing.T) {
	h := newHarness(t, false)
	h.key("q", "Write the report ~")
	if got := strings.Join(h.suggested(), " "); got != "~deep ~medium ~low ~minimal" {
		t.Errorf("~ suggests %q", got)
	}
	h.key("ctrl+n", "ctrl+n", "up", "tab")
	if got := h.model().input.Value(); got != "Write the report ~medium " {
		t.Errorf("picked %q, want the second level", got)
	}
	h.key("enter")
	if got := h.serverTask("Write the report"); got["energy"] != "medium" {
		t.Errorf("energy %v", got["energy"])
	}
	// ~6 is text: nothing to suggest.
	h.key("q", "Dinner for ~6")
	if len(h.suggested()) != 0 || strings.Contains(h.screen(), "use it") {
		t.Errorf("~6 suggests %v", h.suggested())
	}
}

func TestSuggestEscAndCursor(t *testing.T) {
	h := newHarness(t, false)
	h.key("q", "Pay rent #h")
	h.key("esc")
	if h.model().mode != modeAdd || len(h.suggested()) != 0 {
		t.Fatalf("esc should hide the list and keep the line (mode %v)", h.model().mode)
	}
	h.key("o")
	if len(h.suggested()) == 0 {
		t.Error("typing on should show the list again")
	}
	h.key("esc", "esc")
	if h.model().mode != modeNormal {
		t.Error("a second esc should cancel")
	}

	// In the middle of the line, the word is replaced and the rest kept.
	h.key("q", "Pay #w rent")
	for range len(" rent") {
		h.key("left")
	}
	h.key("tab")
	if got := h.model().input.Value(); got != "Pay #Work rent" {
		t.Errorf("made %q", got)
	}
	if got := h.model().input.Position(); got != len("Pay #Work ") {
		t.Errorf("cursor at %d, want after the space", got)
	}

	// No project matches: it says the word stays in the title.
	h.key("esc", "q", "Bug #42")
	if s := h.screen(); !strings.Contains(s, "no project matches #42") {
		t.Errorf("no note for #42:\n%s", s)
	}
	h.key("enter")
	h.serverTask("Bug #42") // enter adds it, #42 and all

	// Inside quotes the parser takes words as typed: nothing to suggest.
	h.key("q", `Read "#h`)
	if len(h.suggested()) != 0 {
		t.Errorf("suggested inside quotes: %v", h.suggested())
	}
}

func TestSuggestWhileEditing(t *testing.T) {
	h := newHarness(t, true)
	h.selectTask("Buy milk")
	h.key("f2", " #wo")
	if got := strings.Join(h.suggested(), " "); got != "#Work" {
		t.Fatalf("editing suggests %q", got)
	}
	if !strings.Contains(h.screen(), "use it") {
		t.Errorf("no hint while editing:\n%s", h.screen())
	}
	h.key("tab", "enter")
	_, task := h.srv.TaskByTitle("Buy milk")
	if task["project_id"] == nil {
		t.Errorf("not moved to #Work: %v", task)
	}
}

func TestSuggestSubProjects(t *testing.T) {
	home, docs, work, wdocs := "p1", "p2", "p3", "p4"
	snap := &store.Snapshot{Projects: map[string]api.Project{
		home:  {ID: home, Name: "Home", Position: 1},
		docs:  {ID: docs, Name: "Docs", Position: 1, ParentID: &home},
		work:  {ID: work, Name: "Work Stuff", Position: 2},
		wdocs: {ID: wdocs, Name: "Tax Docs", Position: 2, ParentID: &work},
	}}
	snap.ProjectNames = []quickadd.Name{{ID: home, Name: "Home"}, {ID: docs, Name: "Docs", ParentID: home},
		{ID: work, Name: "Work Stuff"}, {ID: wdocs, Name: "Tax Docs", ParentID: work}}
	m := Model{snap: snap}
	var got []string
	for _, s := range m.projectSuggestions("doc") {
		got = append(got, s.text+" ("+s.note+")")
	}
	if want := "#Docs (in Home)|#Tax-Docs (in Work Stuff)"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(got, "|"), want)
	}

	// Two projects of one name: each is written with its parents.
	snap.Projects[wdocs] = api.Project{ID: wdocs, Name: "Docs", Position: 2, ParentID: &work}
	snap.ProjectNames[3].Name = "Docs"
	got = nil
	for _, s := range m.projectSuggestions("docs") {
		got = append(got, s.text)
	}
	if want := "#Home/Docs|#Work-Stuff/Docs"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(got, "|"), want)
	}
	// And quick-add reads what is written.
	for i, text := range got {
		r := quickadd.Parse("x "+text, time.Now(), snap.ProjectNames, nil)
		if want := []string{docs, wdocs}[i]; r.Fields.ProjectID == nil || *r.Fields.ProjectID != want {
			t.Errorf("%s: quick-add found %v, want %s", text, r.Fields.ProjectID, want)
		}
	}
}
