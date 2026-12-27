package store

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func TestPrompts(t *testing.T) {
	ctx := context.Background()
	for _, encrypted := range []bool{false, true} {
		srv, st := setup(t, encrypted)
		srv.AddNote("Groceries", "## Not a prompt")
		snap, err := st.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ps, err := st.Prompts(ctx, snap); err != nil || len(ps) != 0 {
			t.Fatalf("encrypted=%v: before any: %v, %v", encrypted, ps, err)
		}

		// More than one line, and lines that look like Markdown.
		gaps := Prompt{"Fill the gaps", "fill noon to 5pm\n- only tasks that don't repeat\n# not a heading\na \\ and *stars*"}
		week := Prompt{"Plan the week", "spread my tasks out"}
		for _, p := range []Prompt{gaps, week} {
			if _, err := st.SavePrompt(ctx, snap, p, ""); err != nil {
				t.Fatalf("encrypted=%v: save: %v", encrypted, err)
			}
		}
		check := func(when string, want ...Prompt) {
			t.Helper()
			if got, err := st.Prompts(ctx, snap); err != nil || !slices.Equal(got, want) {
				t.Errorf("encrypted=%v: %s: %q, %v", encrypted, when, got, err)
			}
		}
		check("saved", gaps, week)
		notes := srv.Notes()
		if len(notes) != 2 || !strings.HasPrefix(notes[PromptsNote], promptsIntro) {
			t.Errorf("encrypted=%v: notes %q", encrypted, notes)
		}

		// Saved again under another name, it keeps its place.
		gaps.Name = "Afternoon"
		if _, err := st.SavePrompt(ctx, snap, gaps, "Fill the gaps"); err != nil {
			t.Fatal(err)
		}
		check("renamed", gaps, week)
		if _, err := st.DeletePrompt(ctx, snap, "Afternoon"); err != nil {
			t.Fatal(err)
		}
		check("deleted", week)
	}
}

// The app writes a note back with backslashes before what Markdown would
// format, and people write headings of any level.
func TestPromptsFromTheApp(t *testing.T) {
	srv, st := setup(t, true)
	srv.AddNote(PromptsNote, "My own words\n\n# One \\- first\n\n\\- a \\*b\\*\n\n### Two\ntext\n")
	ctx := context.Background()
	snap, err := st.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Prompt{{"One - first", "- a *b*"}, {"Two", "text"}}
	if got, err := st.Prompts(ctx, snap); err != nil || !slices.Equal(got, want) {
		t.Errorf("prompts %q, %v", got, err)
	}
	if _, err := st.SavePrompt(ctx, snap, Prompt{"Three", "x"}, ""); err != nil {
		t.Fatal(err)
	}
	if n := srv.Notes()[PromptsNote]; !strings.HasPrefix(n, "My own words\n") {
		t.Errorf("what was written above the prompts is gone: %q", n)
	}
}

func TestSavePromptNeedsFullAccess(t *testing.T) {
	_, st := setupWith(t, false, fakeserver.Options{Scope: "read"})
	ctx := context.Background()
	snap, err := st.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePrompt(ctx, snap, Prompt{"a", "b"}, ""); err == nil || !strings.Contains(err.Error(), "Full access") {
		t.Errorf("a read-only token: %v", err)
	}
}
