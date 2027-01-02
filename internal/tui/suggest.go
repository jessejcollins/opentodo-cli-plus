package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/quickadd"
)

// Suggestions: while the word at the cursor of the add or edit line starts
// with @, # or ~, the labels, projects or energy levels it may stand for are
// listed under the line, as the pickers list them. tab, or enter while the
// word isn't complete yet, puts the chosen one in the line.

// suggestion is one choice: text is what goes in the line ("#Home",
// "@waiting-for"), name how the list shows it and note a dim word after it.
type suggestion struct {
	text, name, note string
	style            lipgloss.Style
}

// sugToken is the word the suggestions are for: its runes [start, end) in
// the line.
type sugToken struct {
	start, end int
	word       string
}

// suggestToken finds the word the cursor is in or just after, when it is an
// @label, #project or ~energy being typed (not inside double quotes, where
// the parser takes words as they are).
func (m Model) suggestToken() (sugToken, bool) {
	if !m.parsing() || m.snap == nil {
		return sugToken{}, false
	}
	v := []rune(m.input.Value())
	pos := min(m.input.Position(), len(v))
	start, end := pos, pos
	for start > 0 && !unicode.IsSpace(v[start-1]) {
		start--
	}
	for end < len(v) && !unicode.IsSpace(v[end]) {
		end++
	}
	if pos == start || !strings.ContainsRune("@#~", v[start]) || strings.Count(string(v[:start]), `"`)%2 == 1 {
		return sugToken{}, false
	}
	return sugToken{start: start, end: end, word: string(v[start:end])}, true
}

// suggestions lists what the word at the cursor may stand for, best first,
// or nothing once esc hid them for that word.
func (m Model) suggestions() (sugToken, []suggestion) {
	tok, ok := m.suggestToken()
	if !ok || tok == m.sugHidden {
		return tok, nil
	}
	typed := strings.TrimRight(tok.word[1:], ",;")
	switch tok.word[0] {
	case '@':
		return tok, m.labelSuggestions(typed)
	case '#':
		return tok, m.projectSuggestions(typed)
	}
	return tok, energySuggestions(typed)
}

// dashed writes a name as one word, as quick-add reads it: "waiting-for".
func dashed(name string) string { return strings.Join(strings.Fields(name), "-") }

// labelSuggestions lists the labels whose names start with typed, then those
// that contain it. When no label has exactly that name, the last choice says
// a new one will be made, as quick-add does.
func (m Model) labelSuggestions(typed string) []suggestion {
	names := slices.Clone(m.snap.LabelNames)
	slices.SortFunc(names, func(a, b quickadd.Name) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	q := agenda.FoldName(typed)
	var prefix, contains []suggestion
	exists := false
	for _, l := range names {
		n := agenda.FoldName(l.Name)
		exists = exists || n == q
		s := suggestion{text: "@" + dashed(l.Name), name: "@" + l.Name, style: sLabel}
		switch {
		case strings.HasPrefix(n, q):
			prefix = append(prefix, s)
		case strings.Contains(n, q):
			contains = append(contains, s)
		}
	}
	out := append(prefix, contains...)
	if q != "" && !exists {
		out = append(out, suggestion{text: "@" + typed, name: "@" + typed, note: "new label", style: sDim})
	}
	return out
}

// projectSuggestions lists the open projects whose names start with typed,
// then those that contain it, in OpenTodo's order. A sub-project shows its
// parent, and is written #Parent/Child when another project has its name.
func (m Model) projectSuggestions(typed string) []suggestion {
	byID := make(map[string]quickadd.Name, len(m.snap.ProjectNames))
	same := map[string]int{}
	for _, p := range m.snap.ProjectNames {
		byID[p.ID] = p
		same[quickadd.FoldProject(p.Name)]++
	}
	names := slices.Clone(m.snap.ProjectNames)
	position := func(id string) float64 { return m.snap.Projects[id].Position }
	slices.SortStableFunc(names, func(a, b quickadd.Name) int {
		return cmp.Or(cmp.Compare(position(a.ID), position(b.ID)), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	q := quickadd.FoldProject(strings.TrimSuffix(typed, "/"))
	if i := strings.LastIndex(typed, "/"); i >= 0 {
		q = quickadd.FoldProject(typed[i+1:]) // #Parent/Ch: match the last part
	}
	var prefix, contains []suggestion
	for _, p := range names {
		n := quickadd.FoldProject(p.Name)
		s := suggestion{text: "#" + dashed(p.Name), name: "#" + p.Name, style: sProject}
		var path []string
		seen := map[string]bool{p.ID: true}
		for up, ok := byID[p.ParentID]; ok && !seen[up.ID]; up, ok = byID[up.ParentID] {
			seen[up.ID] = true
			path = append([]string{up.Name}, path...)
		}
		if len(path) > 0 {
			s.note = "in " + strings.Join(path, "/")
			if same[n] > 1 {
				parts := make([]string, 0, len(path)+1)
				for _, name := range append(path, p.Name) {
					parts = append(parts, dashed(name))
				}
				s.text = "#" + strings.Join(parts, "/")
			}
		}
		switch {
		case strings.HasPrefix(n, q):
			prefix = append(prefix, s)
		case strings.Contains(n, q):
			contains = append(contains, s)
		}
	}
	return append(prefix, contains...)
}

// energySuggestions lists the energy levels that start with typed.
func energySuggestions(typed string) []suggestion {
	var out []suggestion
	for _, l := range energyLevels {
		if l.value != "" && strings.HasPrefix(l.value, strings.ToLower(typed)) {
			out = append(out, suggestion{text: "~" + l.value, name: "~" + l.value, note: energyHelp[l.value],
				style: lipgloss.NewStyle().Foreground(energyColor(l.value))})
		}
	}
	return out
}

var energyHelp = map[string]string{"deep": "needs focus", "medium": "some focus", "low": "easy, for tired moments", "minimal": "for days when little else works"}

// complete reports whether the word already says what s would write, so
// enter adds the task rather than putting s in the line.
func (s suggestion) complete(word string) bool {
	word = strings.TrimRight(word, ",;")
	switch word[0] {
	case '@':
		return agenda.FoldName(word[1:]) == agenda.FoldName(s.text[1:])
	case '#':
		return quickadd.FoldProject(word) == quickadd.FoldProject(s.text)
	}
	return strings.EqualFold(word, s.text)
}

// acceptSuggestion puts s in place of the word at the cursor, followed by a
// space, with the cursor after it.
func (m *Model) acceptSuggestion(tok sugToken, s suggestion) tea.Cmd {
	v := []rune(m.input.Value())
	rest := v[tok.end:]
	line := string(v[:tok.start]) + s.text
	pos := len([]rune(line)) + 1
	if len(rest) == 0 || !unicode.IsSpace(rest[0]) {
		line += " "
	}
	m.input.SetValue(line + string(rest))
	m.input.SetCursor(pos)
	m.sugSel = 0
	return m.schedulePreview()
}

// updateSuggestions handles the keys of the suggestion list while it shows.
func (m Model) updateSuggestions(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	tok, sugs := m.suggestions()
	if len(sugs) == 0 {
		return m, nil, false
	}
	sel := min(m.sugSel, len(sugs)-1)
	switch msg.String() {
	case "up", "ctrl+p", "shift+tab":
		m.sugSel = max(0, sel-1)
		return m, nil, true
	case "down", "ctrl+n":
		m.sugSel = min(len(sugs)-1, sel+1)
		return m, nil, true
	case "tab":
		return m, m.acceptSuggestion(tok, sugs[sel]), true
	case "enter":
		if sugs[sel].complete(tok.word) {
			return m, nil, false
		}
		return m, m.acceptSuggestion(tok, sugs[sel]), true
	case "esc":
		m.sugHidden = tok
		return m, nil, true
	}
	return m, nil, false
}

// renderSuggestions is the list under the add or edit line, or "" when the
// word at the cursor isn't an @label, #project or ~energy.
func (m Model) renderSuggestions(w int) string {
	tok, sugs := m.suggestions()
	if len(sugs) == 0 {
		if tok.word != "" && tok.word[0] == '#' && tok != m.sugHidden {
			return sDim.Italic(true).Render("   no project matches " + tok.word + ": it stays in the title")
		}
		return ""
	}
	sel := min(m.sugSel, len(sugs)-1)
	start := max(0, min(sel-pickerRows/2, len(sugs)-pickerRows))
	end := min(len(sugs), start+pickerRows)
	var lines []string
	for i := start; i < end; i++ {
		s := sugs[i]
		marker, st := "   ", s.style
		if i == sel {
			marker, st = sBar.Render(" ┃ "), st.Bold(true)
		}
		row := marker + st.Render(s.name)
		if s.note != "" {
			row += sDim.Render("  " + s.note)
		}
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 48))[0]
		}
		lines = append(lines, row)
	}
	if more := len(sugs) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	return strings.Join(lines, "\n")
}

// suggestionHint is the key line while the suggestions show.
func (m Model) suggestionHint() (string, bool) {
	tok, sugs := m.suggestions()
	if len(sugs) == 0 {
		return "", false
	}
	what := map[byte]string{'@': "a name no label has makes a new one", '#': "#Parent/Child picks a sub-project", '~': "how much energy it asks for"}
	return keyHint("tab", "use it") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "hide") +
		sDim.Render("    "+what[tok.word[0]]), true
}
