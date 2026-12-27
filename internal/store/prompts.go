package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
)

// Favorite prompts live in one OpenTodo note, so they are on every computer
// and can be edited in the app too. Each heading is a prompt's name and the
// text under it is the prompt. On an encrypted account the note is encrypted
// like the others.

// PromptsNote is the title of the note.
const PromptsNote = "otclip prompts"

const promptsIntro = "The favorite prompts of otclip, the OpenTodo client for the terminal: press I there to use them. Each heading names a prompt, and the text under it is what is asked."

// Prompt is a saved prompt.
type Prompt struct{ Name, Text string }

type promptsNote struct {
	id, version string
	intro       string // what comes before the first heading
	prompts     []Prompt
	shared      bool // in a project someone else shares, which is never encrypted
}

// Prompts returns the saved prompts, in the note's order; none when there is
// no such note yet.
func (s *Store) Prompts(ctx context.Context, snap *Snapshot) ([]Prompt, error) {
	n, err := s.loadPrompts(ctx, snap)
	return n.prompts, err
}

func (s *Store) loadPrompts(ctx context.Context, snap *Snapshot) (promptsNote, error) {
	notes, err := s.API.Notes(ctx)
	if err != nil {
		return promptsNote{}, err
	}
	var found *api.Note
	for i, n := range notes {
		if n.Deleted != nil || strings.TrimSpace(s.decrypt(&Snapshot{}, "note", n.ID, "title", n.Title)) != PromptsNote {
			continue
		}
		// Two computers may each have made one: the older is the one used.
		if found == nil || n.CreatedAt < found.CreatedAt {
			found = &notes[i]
		}
	}
	if found == nil {
		return promptsNote{intro: promptsIntro}, nil
	}
	text := s.decrypt(&Snapshot{}, "note", found.ID, "description", found.Description)
	if Unreadable(text) {
		return promptsNote{}, fmt.Errorf("the note “%s” could not be decrypted", PromptsNote)
	}
	n := parsePrompts(safetext.Text(text))
	n.id, n.version, n.shared = found.ID, found.BodyVersion, s.sharedProject(snap, found.ProjectID)
	return n, nil
}

// SavePrompt saves p, in place of the prompt called replace ("" for none) or
// of the one that has its name.
func (s *Store) SavePrompt(ctx context.Context, snap *Snapshot, p Prompt, replace string) ([]Prompt, error) {
	return s.changePrompts(ctx, snap, func(ps []Prompt) []Prompt {
		var out []Prompt
		done := false
		for _, x := range ps {
			if x.Name != p.Name && (replace == "" || x.Name != replace) {
				out = append(out, x)
			} else if !done {
				out, done = append(out, p), true
			}
		}
		if !done {
			out = append(out, p)
		}
		return out
	})
}

// DeletePrompt removes the prompt called name.
func (s *Store) DeletePrompt(ctx context.Context, snap *Snapshot, name string) ([]Prompt, error) {
	return s.changePrompts(ctx, snap, func(ps []Prompt) []Prompt {
		var out []Prompt
		for _, x := range ps {
			if x.Name != name {
				out = append(out, x)
			}
		}
		return out
	})
}

// changePrompts reads the note, changes its prompts and writes it back. The
// write is refused when the note changed in between, and then tried once
// more on what it says now.
func (s *Store) changePrompts(ctx context.Context, snap *Snapshot, change func([]Prompt) []Prompt) ([]Prompt, error) {
	for try := 0; ; try++ {
		n, err := s.loadPrompts(ctx, snap)
		if err != nil {
			return nil, err
		}
		n.prompts = change(n.prompts)
		err = s.writePrompts(ctx, n)
		var e *api.Error
		if errors.As(err, &e) {
			switch e.Code {
			case "body_changed":
				if try == 0 {
					continue
				}
			case "insufficient_scope":
				err = errors.New("saving prompts needs an API token with Full access")
			}
		}
		return n.prompts, err
	}
}

func (s *Store) writePrompts(ctx context.Context, n promptsNote) error {
	text := n.markdown()
	if n.id == "" {
		body := map[string]any{"title": PromptsNote, "description": text}
		if s.key != nil {
			// The server picks the id, and a sealed value is bound to it:
			// make the note empty, then write its text encrypted.
			body = map[string]any{"title": "", "description": ""}
		}
		made, err := s.API.CreateNote(ctx, body)
		if err != nil || s.key == nil {
			return err
		}
		n.id, n.version = made.ID, made.BodyVersion
	}
	title, err := s.seal("note", n.id, "title", PromptsNote, n.shared)
	if err != nil {
		return err
	}
	desc, err := s.seal("note", n.id, "description", text, n.shared)
	if err != nil {
		return err
	}
	return s.API.UpdateNote(ctx, n.id, n.version, map[string]any{"title": title, "description": desc})
}

var (
	promptHeading = regexp.MustCompile(`^#{1,3}\s+(.*\S)\s*$`)
	// The app writes a note back as Markdown with a backslash before a
	// character that would otherwise format something.
	mdEscape = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!<>~|&])")
)

func parsePrompts(text string) promptsNote {
	var n promptsNote
	var lines []string
	flush := func() {
		body := strings.TrimSpace(strings.Join(lines, "\n"))
		if len(n.prompts) == 0 {
			n.intro = body
		} else {
			n.prompts[len(n.prompts)-1].Text = mdEscape.ReplaceAllString(body, "$1")
		}
		lines = nil
	}
	for _, l := range strings.Split(text, "\n") {
		if m := promptHeading.FindStringSubmatch(l); m != nil {
			flush()
			n.prompts = append(n.prompts, Prompt{Name: mdEscape.ReplaceAllString(m[1], "$1")})
			continue
		}
		lines = append(lines, l)
	}
	flush()
	return n
}

func (n promptsNote) markdown() string {
	var b strings.Builder
	if n.intro != "" {
		b.WriteString(n.intro + "\n\n")
	}
	for _, p := range n.prompts {
		b.WriteString("## " + strings.ReplaceAll(p.Name, `\`, `\\`) + "\n\n")
		for _, l := range strings.Split(strings.TrimSpace(p.Text), "\n") {
			l = strings.ReplaceAll(l, `\`, `\\`)
			if strings.HasPrefix(l, "#") { // not another prompt
				l = `\` + l
			}
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}
