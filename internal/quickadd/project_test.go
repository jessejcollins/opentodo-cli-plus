package quickadd

import (
	"slices"
	"testing"
	"time"
)

func TestFindProject(t *testing.T) {
	// Home
	//   Docs
	//     Tax
	// Work
	//   Docs
	//   Home
	//     Docs
	//   Garden
	projects := []Name{
		{ID: "home", Name: "Home"},
		{ID: "home-docs", Name: "Docs", ParentID: "home"},
		{ID: "home-docs-tax", Name: "Tax", ParentID: "home-docs"},
		{ID: "work", Name: "Work"},
		{ID: "work-docs", Name: "Docs", ParentID: "work"},
		{ID: "a-work-home", Name: "Home", ParentID: "work"},
		{ID: "work-home-docs", Name: "Docs", ParentID: "a-work-home"},
		{ID: "garden", Name: "Garden Plan", ParentID: "work"},
	}
	cases := []struct{ typed, want string }{
		{"Home", "home"}, // nearer to the top than a-work-home
		{"DOCS", "home-docs"},
		{"garden-plan", "garden"},
		{"gard", "garden"},
		{"g", "garden"},
		{"arden", ""},
		{"ho", ""}, // the start of two names

		{"Home/Docs/Tax", "home-docs-tax"},
		{"docs/tax", "home-docs-tax"}, // the first step can be anywhere
		{"Work/Docs", "work-docs"},
		{"Work/Home/Docs", "work-home-docs"},
		{"work/GardenPlan", "garden"},
		{"Home/Docs", ""}, // two projects fit
		{"Work/Tax", ""},  // not directly in Work
		{"Home/Tax", ""},
		{"Work/Gard", ""}, // a path needs whole names
		{"Wor/Garden-Plan", ""},

		{"/", ""},
		{"/Home", ""},
		{"Home/", ""},
		{"Home//Docs", ""},
		{"Work/-/Docs", ""},
		{"-", ""},
		{"_-_", ""},
	}
	for _, c := range cases {
		if p, ok := findProject(c.typed, projects); p.ID != c.want || ok != (c.want != "") {
			t.Errorf("findProject(%q) = %q, %v, want %q", c.typed, p.ID, ok, c.want)
		}
	}
}

// Dashes alone are no name, even when there is only one project to mean.
func TestFindProjectNeedsLetters(t *testing.T) {
	if p, ok := findProject("-", []Name{{ID: "p", Name: "Home"}}); ok {
		t.Errorf("found %v", p)
	}
}

func TestFindProjectLowestIDOfEquals(t *testing.T) {
	projects := []Name{{ID: "c", Name: "Home"}, {ID: "a", Name: "home"}, {ID: "b", Name: "HOME"}}
	for range 2 {
		if p, _ := findProject("home", projects); p.ID != "a" {
			t.Errorf("found %q, want a", p.ID)
		}
		slices.Reverse(projects)
	}
}

// A project whose parent isn't in the list counts as being at the top, which is
// where otclip lists it.
func TestFindProjectMissingParent(t *testing.T) {
	projects := []Name{
		{ID: "work", Name: "Work"},
		{ID: "a", Name: "Docs", ParentID: "work"},
		{ID: "b", Name: "Docs", ParentID: "gone"},
	}
	for typed, want := range map[string]string{"docs": "b", "work/docs": "a", "gone/docs": ""} {
		if p, _ := findProject(typed, projects); p.ID != want {
			t.Errorf("findProject(%q) = %q, want %q", typed, p.ID, want)
		}
	}
}

func TestFindProjectParentLoop(t *testing.T) {
	projects := []Name{
		{ID: "a", Name: "Chicken", ParentID: "b"},
		{ID: "b", Name: "Egg", ParentID: "a"},
		{ID: "c", Name: "Self", ParentID: "c"},
		{ID: "x", Name: "Top"},
		{ID: "y", Name: "Middle", ParentID: "x"},
		{ID: "z", Name: "Egg", ParentID: "y"},
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for typed, want := range map[string]string{
			"chicken":             "a",
			"egg":                 "z", // the other one is never at the top
			"chicken/egg":         "b",
			"egg/chicken/egg":     "b",
			"self/self/self/self": "c",
			"egg/self":            "",
		} {
			if p, _ := findProject(typed, projects); p.ID != want {
				t.Errorf("findProject(%q) = %q, want %q", typed, p.ID, want)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("still following the parents")
	}
}
