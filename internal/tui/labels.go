package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// labelPicks lists the account's labels for the label picker: the ones every
// task of ts has first, then those some have, then the others, each part by
// name.
func (m Model) labelPicks(ts []api.Task) []pick {
	if m.snap == nil {
		return nil
	}
	out := make([]pick, 0, len(m.snap.Labels))
	for _, l := range m.snap.Labels {
		n := 0
		for _, t := range ts {
			if slices.Contains(t.Labels, l.ID) {
				n++
			}
		}
		out = append(out, pick{id: l.ID, name: l.Name, on: n == len(ts), count: n})
	}
	slices.SortFunc(out, func(a, b pick) int {
		return cmp.Or(cmp.Compare(boolRank(!a.on), boolRank(!b.on)), cmp.Compare(boolRank(a.count == 0), boolRank(b.count == 0)),
			cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), cmp.Compare(a.id, b.id))
	})
	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// typedLabel is the name typed in the label picker, without its @.
func (m Model) typedLabel() string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.input.Value()), "@"))
}

// filteredLabelPicks narrows the label picker to the typed text: names that
// start with it first, then names that contain it. When no label has exactly
// that name, the last choice creates it.
func (m Model) filteredLabelPicks() []pick {
	typed := m.typedLabel()
	if typed == "" {
		return m.picks
	}
	q := agenda.FoldName(typed)
	var prefix, contains []pick
	exists := false
	for _, p := range m.picks {
		name := agenda.FoldName(p.name)
		exists = exists || name == q
		switch {
		case strings.HasPrefix(name, q):
			prefix = append(prefix, p)
		case strings.Contains(name, q):
			contains = append(contains, p)
		}
	}
	out := append(prefix, contains...)
	if !exists {
		out = append(out, pick{name: typed, create: true})
	}
	return out
}

// updateLabelPicker handles the label picker's own keys; others go to the
// filter input.
func (m Model) updateLabelPicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	picks := m.filteredLabelPicks()
	switch msg.String() {
	case "up", "ctrl+p", "shift+tab":
		if m.pickSel > 0 {
			m.pickSel--
		}
		return m, nil, true
	case "down", "ctrl+n", "tab":
		if m.pickSel < len(picks)-1 {
			m.pickSel++
		}
		return m, nil, true
	case "enter":
		ts := m.targets
		m.endInput()
		if len(picks) == 0 {
			return m, m.flash("No labels yet: press "+keyName(m.keys.Labels)+" and type a name to create one", false), true
		}
		return m, m.toggleLabelAll(ts, picks[min(m.pickSel, len(picks)-1)]), true
	}
	return m, nil, false
}

// toggleLabelAll adds the picked label to the tasks of ts that lack it, or
// takes it off them all when they all have it.
func (m *Model) toggleLabelAll(ts []api.Task, p pick) tea.Cmd {
	done := "Labels of %s: + @" + p.name
	if p.on {
		done = "Labels of %s: − @" + p.name
	} else if p.id != "" {
		ts = slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return slices.Contains(t.Labels, p.id) })
	}
	if p.create {
		// One new label, whichever of the tasks gets it first.
		st, id := m.st, ""
		p.make = func(ctx context.Context) (string, error) {
			if id != "" {
				return id, nil
			}
			l, err := st.CreateLabel(ctx, p.name)
			if err != nil {
				return "", err
			}
			id = l.ID
			return id, nil
		}
	}
	return m.forEach(ts, done, "labels of", func(t api.Task) tea.Cmd { return m.toggleLabel(t, p) })
}

// toggleLabel adds the picked label to t, creating it first when it is new,
// or takes it off when t has it. Undo puts t's labels back as they were; a
// label that was created stays.
func (m *Model) toggleLabel(t api.Task, p pick) tea.Cmd {
	st := m.st
	name := "@" + p.name
	old := append([]string{}, t.Labels...) // never nil: null isn't a list of labels
	save := func(ctx context.Context, labels []string) error {
		_, err := st.API.UpdateTask(ctx, t.ID, map[string]any{"labels": labels})
		return err
	}
	undo := &undoEntry{desc: "labels of " + quote(t), run: func(ctx context.Context) error { return save(ctx, old) }}
	if p.on {
		rest := slices.DeleteFunc(slices.Clone(old), func(id string) bool { return id == p.id })
		return m.run(t.ID, effEdit, "− "+name, func(ctx context.Context) actionMsg {
			if err := save(ctx, rest); err != nil {
				return actionMsg{err: fmt.Errorf("remove %s from %s: %w", name, quote(t), err)}
			}
			return actionMsg{ok: "Removed " + name + " from " + quote(t), undo: undo}
		})
	}
	return m.run(t.ID, effEdit, "+ "+name, func(ctx context.Context) actionMsg {
		id, ok := p.id, "Added "+name+" to "+quote(t)
		if p.create {
			var err error
			if id, err = p.make(ctx); err != nil {
				return actionMsg{err: fmt.Errorf("create label %s: %w", name, err)}
			}
			ok = "Added the new label " + name + " to " + quote(t)
		}
		if err := save(ctx, append(slices.Clone(old), id)); err != nil {
			return actionMsg{err: fmt.Errorf("add %s to %s: %w", name, quote(t), err)}
		}
		return actionMsg{ok: ok, undo: undo}
	})
}

// renderLabelPicker is the label picker's part of the footer: the filter and
// the labels, with a check mark on the ones the task has.
func (m Model) renderLabelPicker(w int) string {
	picks := m.filteredLabelPicks()
	lines := []string{sPrompt.Render("@ Labels of "+m.targetName()+"  ") + m.input.View()}
	if len(picks) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render("   no labels yet: type a name to create one")), "\n")
	}
	sel := min(m.pickSel, len(picks)-1)
	start := max(0, min(sel-pickerRows/2, len(picks)-pickerRows))
	end := min(len(picks), start+pickerRows)
	for i := start; i < end; i++ {
		p := picks[i]
		check, name, st := "  ", "@"+p.name, sLabel
		switch {
		case p.create:
			check, name, st = sDim.Render("+ "), "create @"+p.name, sDim
		case p.on:
			check = sOK.Render("✓ ")
		}
		marker := "   "
		if i == sel {
			marker, st = sBar.Render(" ┃ "), st.Bold(true)
		}
		row := marker + check + st.Render(name)
		if p.count > 0 && !p.on {
			row += sDim.Render(fmt.Sprintf("  on %d of %d", p.count, len(m.targets)))
		}
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 40))[0]
		}
		lines = append(lines, row)
	}
	if more := len(picks) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	return strings.Join(lines, "\n")
}

// searchHint lists, while a search's last word is an @label or a #project
// being typed, the labels or projects it stands for, so the names don't have
// to be remembered.
func (m Model) searchHint() string {
	words := strings.Fields(m.input.Value())
	if m.snap == nil || len(words) == 0 || strings.HasSuffix(m.input.Value(), " ") {
		return ""
	}
	last := words[len(words)-1]
	var names []string
	switch {
	case strings.HasPrefix(last, "@"):
		for _, l := range agenda.LabelsMatching(m.snap.Labels, last[1:]) {
			names = append(names, sLabel.Render("@"+strings.ReplaceAll(l.Name, " ", "-")))
		}
		if len(names) == 0 {
			return sDim.Italic(true).Render("no label starts with " + last)
		}
	case strings.HasPrefix(last, "#"):
		for _, p := range agenda.ProjectsMatching(m.snap.Projects, last[1:]) {
			names = append(names, sProject.Render("#"+strings.ReplaceAll(p.Name, " ", "-")))
		}
		if len(names) == 0 {
			return sDim.Italic(true).Render("no project starts with " + last)
		}
	default:
		return ""
	}
	const most = 8
	if more := len(names) - most; more > 0 {
		names = append(names[:most], sDim.Render(fmt.Sprintf("… %d more", more)))
	}
	return strings.Join(names, "  ")
}
