package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// Asking: I asks an AI tool on this computer (Claude) to plan changes to the
// tasks. It gets the open tasks and what the user typed, and answers with
// suggestions. They are shown as a list to check, and only the ones kept are
// made, as one change with one undo. Favorite prompts are kept in a note in
// OpenTodo (see store.Prompts).

// askTimeout is how long an answer may take.
const askTimeout = 5 * time.Minute

// askState is everything about asking.
type askState struct {
	on bool // the user agreed to send the tasks

	model, effort string // to ask with; empty is the tool's own default

	prompts []store.Prompt
	loaded  bool
	loadErr error
	sel     int
	seq     int // of the newest load, save or question: older answers are dropped

	text string // the prompt asked, or being written
	name string // the favorite it came from, if any
	back mode   // where naming a favorite goes back to
	err  error  // why the last question failed

	request assist.Request
	started time.Time
	cancel  context.CancelFunc

	summary string
	rows    []askRow
	dropped int
	marked  bool // only the marked tasks were sent
}

// askRow is one suggested change.
type askRow struct {
	task    api.Task
	change  assist.Change
	on      bool
	when    string // "no time → 13:00", "" when its date and time stay
	other   string // what else changes
	sort    string
	repeats bool
}

type promptsMsg struct {
	seq     int
	prompts []store.Prompt
	err     error
	ok      string // what a save or a deletion did
}

type answerMsg struct {
	seq  int
	plan assist.Plan
	err  error
}

func (m Model) toolName() string {
	if m.opt.Assistant == nil {
		return "Claude"
	}
	return m.opt.Assistant.Name()
}

// openAsk starts asking: the question whether to turn it on, the first
// time, then the favorite prompts.
func (m *Model) openAsk() tea.Cmd {
	if m.opt.Assistant == nil {
		return m.flash("Asking an assistant isn't available here", true)
	}
	if err := m.opt.Assistant.Ready(); err != nil {
		return m.flash(err.Error(), true)
	}
	if m.snap == nil {
		return nil
	}
	if !m.ask.on {
		m.mode = modeAskConsent
		m.ensureVisible()
		return nil
	}
	m.ask.sel, m.ask.err = 0, nil
	m.mode = modePrompts
	m.ensureVisible()
	return m.loadPrompts()
}

func (m *Model) loadPrompts() tea.Cmd {
	st, snap := m.st, m.snap
	return m.promptsCmd("", func(ctx context.Context) ([]store.Prompt, error) { return st.Prompts(ctx, snap) })
}

// promptsCmd runs fn, which returns the prompts as they are after it; ok is
// what to say then.
func (m *Model) promptsCmd(ok string, fn func(ctx context.Context) ([]store.Prompt, error)) tea.Cmd {
	m.ask.seq++
	seq := m.ask.seq
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		ps, err := fn(ctx)
		return promptsMsg{seq: seq, prompts: ps, err: err, ok: ok}
	}
}

func (m Model) gotPrompts(msg promptsMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.ask.seq {
		return m, nil
	}
	if msg.err != nil {
		if msg.ok != "" { // a change: the list stays as it was
			return m, m.flash("Favorite prompts: "+msg.err.Error(), true)
		}
		m.ask.loadErr = msg.err
		return m, nil
	}
	m.ask.prompts, m.ask.loaded, m.ask.loadErr = msg.prompts, true, nil
	m.ask.sel = min(m.ask.sel, len(m.ask.prompts))
	m.ensureVisible()
	if msg.ok != "" {
		return m, m.flash(msg.ok, false)
	}
	return m, nil
}

// updateAsk handles the keys of every screen of asking.
func (m Model) updateAsk(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeAskConsent:
		return m.updateConsent(msg)
	case modePrompts:
		return m.updatePrompts(msg)
	case modePrompt:
		return m.updatePrompt(msg)
	case modePromptName:
		return m.updatePromptName(msg)
	case modeDeletePrompt:
		name := m.ask.prompts[m.ask.sel].Name
		m.mode = modePrompts
		m.ensureVisible()
		if s := msg.String(); s != "y" && s != "Y" {
			return m, nil
		}
		st, snap := m.st, m.snap
		return m, m.promptsCmd("Deleted the prompt “"+name+"”", func(ctx context.Context) ([]store.Prompt, error) {
			return st.DeletePrompt(ctx, snap, name)
		})
	case modeAsking:
		if s := msg.String(); s == "esc" || s == "ctrl+c" {
			m.ask.cancel()
			m.ask.seq++ // its answer is no longer wanted
			return m, m.writePrompt(m.ask.text, m.ask.name)
		}
		return m, nil
	case modePlan:
		return m.updatePlan(msg)
	}
	return m, nil
}

func (m Model) updateConsent(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if s := msg.String(); s != "enter" && s != "y" && s != "Y" {
		m.endInput()
		return m, nil
	}
	m.endInput()
	saved := m.setAsk(true)
	return m, tea.Batch(saved, m.openAsk())
}

// setAsk turns asking on or off, and keeps that in the config file.
func (m *Model) setAsk(on bool) tea.Cmd {
	m.ask.on = on
	value, says := "off", "Asking "+m.toolName()+" is off"
	if on {
		value, says = strings.ToLower(m.toolName()), "Asking "+m.toolName()+" is on"
	}
	if m.opt.SaveSetting == nil {
		return m.flash(says+" (until you quit: there is no config file to keep it in)", false)
	}
	if err := m.opt.SaveSetting("assistant", value); err != nil {
		return m.flash(says+", but it couldn't be saved: "+err.Error(), true)
	}
	return m.flash(says, false)
}

// updatePrompts is the list of favorites; the last row writes a new prompt.
func (m Model) updatePrompts(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ps := m.ask.prompts
	m.ask.sel = min(m.ask.sel, len(ps))
	favorite := m.ask.sel < len(ps)
	switch msg.String() {
	case "esc", "ctrl+c", "q":
		m.endInput()
	case "up", "k", "ctrl+p", "shift+tab":
		m.ask.sel = max(m.ask.sel-1, 0)
	case "down", "j", "ctrl+n", "tab":
		m.ask.sel = min(m.ask.sel+1, len(ps))
	case "n":
		return m, m.writePrompt("", "")
	case "e", "f2":
		if favorite {
			return m, m.writePrompt(ps[m.ask.sel].Text, ps[m.ask.sel].Name)
		}
		return m, m.writePrompt("", "")
	case "delete", "backspace":
		if favorite {
			m.mode = modeDeletePrompt
			m.ensureVisible()
		}
	case "enter":
		if favorite && strings.TrimSpace(ps[m.ask.sel].Text) != "" {
			m.ask.text, m.ask.name = ps[m.ask.sel].Text, ps[m.ask.sel].Name
			return m, m.askNow()
		}
		if favorite {
			return m, m.writePrompt("", ps[m.ask.sel].Name)
		}
		return m, m.writePrompt("", "")
	default:
		if key.Matches(msg, m.keys.Ask) { // the key that opened it closes it
			m.endInput()
		}
	}
	return m, nil
}

// writePrompt opens the editor on text, the favorite called name if any.
func (m *Model) writePrompt(text, name string) tea.Cmd {
	m.ask.text, m.ask.name = text, name
	m.mode = modePrompt
	m.notes.Placeholder = "what " + m.toolName() + " should do with your tasks"
	m.notes.SetValue(text)
	m.ensureVisible()
	return m.notes.Focus()
}

func (m Model) updatePrompt(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.ask.text = strings.TrimSpace(m.notes.Value())
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		m.mode = modePrompts
		m.ask.err = nil
		m.ensureVisible()
		return m, nil
	case "enter":
		if m.ask.text == "" {
			return m, nil
		}
		return m, m.askNow()
	case "ctrl+s":
		if m.ask.text == "" {
			return m, nil
		}
		return m, m.namePrompt()
	}
	var cmd tea.Cmd
	m.notes, cmd = m.notes.Update(msg)
	m.ensureVisible() // the editor grows with its lines
	return m, cmd
}

// namePrompt asks what to call the prompt, to save it as a favorite.
func (m *Model) namePrompt() tea.Cmd {
	m.ask.back = m.mode
	name := m.ask.name
	if name == "" {
		name, _, _ = strings.Cut(m.ask.text, "\n")
		if r := []rune(strings.TrimSpace(name)); len(r) > 40 {
			name = strings.TrimSpace(string(r[:40]))
		}
	}
	return m.startInput(modePromptName, name, "a name for this prompt")
}

func (m Model) updatePromptName(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	returnTo := func() tea.Cmd {
		m.input.Blur()
		m.mode = m.ask.back
		m.ensureVisible()
		return nil
	}
	switch msg.String() {
	case "esc", "ctrl+c":
		returnTo()
		return m, nil
	case "enter":
		name := strings.TrimSpace(m.input.Value())
		if name == "" {
			return m, nil
		}
		returnTo()
		p, old := store.Prompt{Name: name, Text: m.ask.text}, m.ask.name
		m.ask.name = name
		st, snap := m.st, m.snap
		return m, m.promptsCmd("Saved the prompt “"+name+"” in OpenTodo", func(ctx context.Context) ([]store.Prompt, error) {
			return st.SavePrompt(ctx, snap, p, old)
		})
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// askTasks is the tasks to send: the marked ones, or every open task.
func (m Model) askTasks() (ts []api.Task, marked bool) {
	if len(m.marks.on) > 0 {
		ts, marked = m.acting(), true
	} else {
		ts = agenda.WithoutKept(m.snap.Tasks)
	}
	return slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool {
		return t.CompletedAt != nil || t.DeletedAt != nil || store.Unreadable(t.Title)
	}), marked
}

// askNow sends the prompt with the tasks.
func (m *Model) askNow() tea.Cmd {
	ts, marked := m.askTasks()
	if len(ts) == 0 {
		m.endInput()
		return m.flash("There are no open tasks to ask about", false)
	}
	list := m.view.String()
	if v, ok := m.currentView(); ok {
		list = v.Name
	}
	req := assist.Build(assist.Input{Prompt: m.ask.text, Now: m.today(), List: list, Tasks: ts,
		Projects: m.snap.Projects, Labels: m.snap.Labels, Focus: m.focusSet, Me: m.meID()})
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	m.ask.seq++
	m.ask.request, m.ask.marked, m.ask.started, m.ask.cancel, m.ask.err = req, marked, time.Now(), cancel, nil
	m.notes.Blur()
	m.mode = modeAsking
	m.ensureVisible()
	seq, tool := m.ask.seq, m.opt.Assistant
	q := assist.Question{Instructions: assist.Instructions, Request: req.Text, Schema: assist.Schema, Model: m.ask.model, Effort: m.ask.effort}
	return func() tea.Msg {
		defer cancel()
		answer, err := tool.Ask(ctx, q)
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("no answer after %d minutes", int(askTimeout.Minutes()))
		}
		if err != nil {
			return answerMsg{seq: seq, err: err}
		}
		plan, err := req.Read(answer)
		return answerMsg{seq: seq, plan: plan, err: err}
	}
}

func (m Model) gotAnswer(msg answerMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.ask.seq || m.mode != modeAsking {
		return m, nil
	}
	if msg.err != nil {
		cmd := m.writePrompt(m.ask.text, m.ask.name)
		m.ask.err = msg.err
		m.ensureVisible()
		return m, cmd
	}
	m.ask.summary, m.ask.dropped, m.ask.sel = msg.plan.Summary, len(msg.plan.Dropped), 0
	m.ask.rows = nil
	for _, c := range msg.plan.Changes {
		t, ok := m.byID[c.TaskID]
		if !ok || t.CompletedAt != nil {
			continue
		}
		p, err := planChange(t, c, m.snap, m.today())
		if err != nil {
			m.ask.dropped++
			continue
		}
		if p.empty() {
			continue
		}
		// A repeating task moves as a whole: that has to be asked for here.
		r := askRow{task: t, change: c, repeats: t.IsSeries(), on: !t.IsSeries(), sort: "9999"}
		due := t.Due
		if d, changed := p.patch["due"]; changed {
			due = nil
			if d, ok := d.(api.Due); ok {
				due = &d
			}
			r.when = whenChange(t.Due, due, m.today())
		}
		if due != nil {
			r.sort = due.Date + cmp.Or(due.Time, "99:99")
		}
		r.other = strings.Join(slices.DeleteFunc(slices.Clone(p.changes), func(s string) bool { return s == p.day }), ", ")
		m.ask.rows = append(m.ask.rows, r)
	}
	slices.SortStableFunc(m.ask.rows, func(a, b askRow) int { return cmp.Compare(a.sort, b.sort) })
	m.mode = modePlan
	m.ensureVisible()
	return m, nil
}

// whenChange says how a task's date and time change; a day that stays the
// same isn't named.
func whenChange(from, to *api.Due, now time.Time) string {
	say := func(d *api.Due, day bool) string {
		switch {
		case d == nil:
			return "no date"
		case !day && d.Time == "":
			return "no time"
		case !day:
			return d.Time
		}
		return strings.TrimSpace(shortDate(d.Date, now) + " " + d.Time)
	}
	days := from == nil || to == nil || from.Date != to.Date || to.Date != now.Format(time.DateOnly)
	return say(from, days) + " → " + say(to, days)
}

// planChange works out what c changes in t, checked as any edit is.
func planChange(t api.Task, c assist.Change, snap *store.Snapshot, today time.Time) (editPlan, error) {
	f := api.QuickAddFields{Priority: c.Priority, Evening: c.Evening, ProjectID: c.Project}
	if c.Deadline != nil && *c.Deadline != "" {
		f.Deadline = c.Deadline
	}
	if c.Energy != nil && *c.Energy != "" {
		f.Energy = c.Energy
	}
	if c.Minutes != nil && *c.Minutes > 0 {
		f.Estimate = c.Minutes
	}
	if c.Project != nil && t.ParentID != nil && *c.Project != currentProject(t) {
		return editPlan{}, errors.New("a subtask stays in its parent’s project")
	}
	p, err := planEdit(t, store.Draft{Fields: f}, snap, today)
	if err != nil {
		return p, err
	}
	switch {
	case c.Date != nil && *c.Date == "":
		if t.IsSeries() {
			return p, errors.New("a repeating task needs a date")
		}
		if t.Due != nil {
			p.day = "no date"
			p.set("due", nil, *t.Due, p.day)
		}
	case c.Date != nil || c.Time != nil:
		w := agenda.When{Date: ptrString(c.Date), Time: ptrString(c.Time), NoTime: c.Time != nil && *c.Time == ""}
		if w.Date == "" && w.NoTime && t.Due == nil {
			break // no date and no time already
		}
		n := len(p.changes)
		if err := p.setDue(t, w, snap, today); err != nil {
			return p, err
		}
		if len(p.changes) > n {
			p.day = p.changes[n]
		}
	}
	if c.Deadline != nil && *c.Deadline == "" && deadlineOf(t) != "" {
		p.set("deadline", nil, *t.Deadline, "no deadline")
	}
	if c.Energy != nil && *c.Energy == "" && energyOf(t) != "" {
		p.set("energy", nil, *t.Energy, "no energy level")
	}
	if c.Minutes != nil && *c.Minutes == 0 && t.Estimate != nil && *t.Estimate > 0 {
		p.set("estimate_minutes", nil, *t.Estimate, "no estimate")
	}
	labels := slices.DeleteFunc(slices.Clone(t.Labels), func(id string) bool { return slices.Contains(c.Remove, id) })
	var said []string
	for _, id := range c.Remove {
		if slices.Contains(t.Labels, id) {
			said = append(said, "− @"+snap.Labels[id].Name)
		}
	}
	for _, id := range c.Add {
		if !slices.Contains(labels, id) {
			labels = append(labels, id)
			said = append(said, "+ @"+snap.Labels[id].Name)
		}
	}
	if len(said) > 0 {
		p.set("labels", append([]string{}, labels...), append([]string{}, t.Labels...), strings.Join(said, " "))
	}
	return p, nil
}

// updatePlan is the list of suggestions.
func (m Model) updatePlan(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := m.ask.rows
	switch msg.String() {
	case "esc", "ctrl+c", "q":
		m.endInput()
		return m, m.flash("No changes made", false)
	case "up", "k", "ctrl+p", "shift+tab":
		m.ask.sel = max(m.ask.sel-1, 0)
	case "down", "j", "ctrl+n", "tab":
		m.ask.sel = max(min(m.ask.sel+1, len(rows)-1), 0)
	case "space", "x":
		if len(rows) > 0 {
			rows = slices.Clone(rows)
			rows[m.ask.sel].on = !rows[m.ask.sel].on
			m.ask.rows = rows
		}
	case "e":
		return m, m.writePrompt(m.ask.text, m.ask.name)
	case "s", "ctrl+s":
		return m, m.namePrompt()
	case "enter":
		m.endInput()
		return m, m.applyPlan()
	}
	return m, nil
}

// applyPlan makes the changes that are checked.
func (m *Model) applyPlan() tea.Cmd {
	changes := map[string]assist.Change{}
	var ts []api.Task
	for _, r := range m.ask.rows {
		// As it is now: it may have changed on another device meanwhile.
		if t, ok := m.byID[r.task.ID]; r.on && ok && t.CompletedAt == nil && t.DeletedAt == nil {
			ts = append(ts, t)
			changes[t.ID] = r.change
		}
	}
	if len(ts) == 0 {
		return m.flash("No changes made", false)
	}
	m.clearMarks()
	st, snap, now, undoKey := m.st, m.snap, m.today(), keyName(m.keys.Undo)
	return m.forEach(ts, "Made "+m.toolName()+"’s changes to %s", m.toolName()+"’s changes to", func(t api.Task) tea.Cmd {
		p, err := planChange(t, changes[t.ID], snap, now)
		if err != nil {
			return m.flash(err.Error(), true)
		}
		if p.empty() {
			return m.flash(quote(t)+" is like that already", false)
		}
		kind, label := effEdit, "✦"
		if p.day != "" || p.project != nil {
			kind, label = effMove, cmp.Or(p.day, "✦")
		}
		return m.run(t.ID, kind, label, func(ctx context.Context) actionMsg { return applyEdit(ctx, st, snap, t, p, undoKey) })
	})
}

// renderAsk is what the screens of asking show in the footer.
func (m Model) renderAsk(w int) (top, bottom string) {
	tool := m.toolName()
	const gap = "   "
	switch m.mode {
	case modeAskConsent:
		lines := []string{sPrompt.Render("✦ Ask " + tool + " about your tasks?"), ""}
		text := "Each time you ask, otclip sends your open tasks to " + m.opt.Assistant.Company() + ", through the " + tool +
			" you are signed in to on this computer: titles, projects, labels, dates, estimates and the like. Notes are never sent, nor your server's address or token. " +
			tool + " only suggests: you see every change before it is made."
		if m.st.Encrypted() {
			text += " Your account is end-to-end encrypted, and what is sent this way is not."
		}
		lines = append(lines, strings.Split(lipgloss.NewStyle().Width(min(w, 90)).Render(text), "\n")...)
		return strings.Join(lines, "\n"), keyHint("enter", "turn it on") + gap + keyHint("esc", "cancel") +
			sDim.Render("    the settings ("+keyName(m.keys.Settings)+") turn it off again")
	case modePrompts, modeDeletePrompt:
		return m.renderPrompts(w)
	case modePrompt:
		title := "✦ Ask " + tool
		if m.ask.name != "" {
			title += " · " + m.ask.name
		}
		top = sPrompt.Render(title) + "\n" + m.notes.View()
		if m.ask.err != nil {
			top += "\n" + sErr.Render("✗  ") + ansi.Truncate(m.ask.err.Error(), max(1, w-3), "…")
		}
		newLine := "alt+enter"
		if m.shiftEnter {
			newLine = "shift+enter"
		}
		ts, marked := m.askTasks()
		what := "about your " + plural(len(ts), "open task")
		if marked {
			what = "about the " + plural(len(ts), "marked task")
		}
		return top, keyHint("enter", "ask") + gap + keyHint(newLine, "new line") + gap + keyHint("^S", "save as favorite") + gap +
			keyHint("esc", "back") + sDim.Render("    "+what)
	case modePromptName:
		return sPrompt.Render("✦ Save the prompt as  ") + m.input.View(), keyHint("enter", "save") + gap + keyHint("esc", "cancel") +
			sDim.Render("    in the note “"+store.PromptsNote+"” in OpenTodo")
	case modeAsking:
		secs := int(time.Since(m.ask.started).Seconds())
		what := plural(m.ask.request.Sent, "open task")
		if m.ask.marked {
			what = plural(m.ask.request.Sent, "marked task")
		}
		if m.ask.request.LeftOut > 0 {
			what = fmt.Sprintf("the first %d of %d open tasks, by date", m.ask.request.Sent, m.ask.request.Sent+m.ask.request.LeftOut)
		}
		first, _, _ := strings.Cut(m.ask.text, "\n")
		top = sPrompt.Render("✦ "+cmp.Or(m.ask.name, ansi.Truncate(first, max(10, w-6), "…"))) + "\n" +
			m.spin.View() + " " + tool + " is looking at " + what + sDim.Render(fmt.Sprintf("  %ds", secs))
		return top, keyHint("esc", "stop")
	}
	return m.renderPlan(w)
}

// window is the part of n rows to show around sel, size at most.
func window(n, sel, size int) (start, end int) {
	start = max(0, min(sel-size/2, n-size))
	return start, min(n, start+size)
}

func (m Model) renderPrompts(w int) (top, bottom string) {
	ps := m.ask.prompts
	lines := []string{sPrompt.Render("✦ Ask " + m.toolName())}
	sel := min(m.ask.sel, len(ps))
	start, end := window(len(ps)+1, sel, pickerRows+1)
	if start > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", start)))
	}
	for i := start; i < end; i++ {
		marker, name, about := "   ", "+ a new prompt", ""
		if i < len(ps) {
			name = ps[i].Name
			first, _, _ := strings.Cut(ps[i].Text, "\n")
			if strings.TrimSpace(first) != strings.TrimSpace(name) {
				about = first
			}
		} else if i != sel {
			name = sDim.Render(name)
		}
		if i == sel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(name)
		}
		row := marker + name
		if about != "" {
			row += sDim.Render("  " + about)
		}
		row = ansi.Truncate(row, w, "…")
		if i == sel {
			row = m.highlight([]string{row}, true, w)[0]
		}
		lines = append(lines, row)
	}
	if more := len(ps) + 1 - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	switch {
	case m.ask.loadErr != nil:
		lines = append(lines, sErr.Render("✗  ")+"Couldn't load your favorite prompts: "+m.ask.loadErr.Error())
	case !m.ask.loaded:
		lines = append(lines, sDim.Italic(true).Render("   loading your favorite prompts…"))
	}
	if m.mode == modeDeletePrompt {
		return sErr.Render("Delete the prompt “" + ps[sel].Name + "”?"), keyHint("y", "delete") + "   " + keyHint("any other key", "cancel")
	}
	bottom = keyHint("enter", "write one")
	if sel < len(ps) {
		bottom = keyHint("enter", "ask") + "   " + keyHint("e", "edit first") + "   " + keyHint("n", "new") + "   " + keyHint("del", "delete")
	}
	return strings.Join(lines, "\n"), bottom + "   " + keyHint("↑ ↓", "choose") + "   " + keyHint("esc", "cancel")
}

func (m Model) renderPlan(w int) (top, bottom string) {
	rows := m.ask.rows
	var lines []string
	summary := strings.Split(lipgloss.NewStyle().Width(max(10, min(w, 110)-2)).Render(cmp.Or(m.ask.summary, "No summary.")), "\n")
	if len(summary) > 4 {
		summary = append(summary[:3], strings.TrimRight(summary[3], " ")+"…")
	}
	for i, l := range summary {
		mark := "  "
		if i == 0 {
			mark = sPrompt.Render("✦ ")
		}
		lines = append(lines, mark+l)
	}
	if len(rows) > 0 {
		lines = append(lines, "")
	}
	kept, repeating := 0, false
	titleW := 0
	for _, r := range rows {
		if r.on {
			kept++
		}
		repeating = repeating || r.repeats
		titleW = max(titleW, lipgloss.Width(r.task.Title))
	}
	titleW = min(titleW, max(12, w/2-8))
	whenW := 0
	for _, r := range rows {
		whenW = max(whenW, lipgloss.Width(r.when))
	}
	start, end := window(len(rows), m.ask.sel, max(4, m.height-18))
	if start > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", start)))
	}
	pad := func(s string, n int) string { return s + strings.Repeat(" ", max(0, n-lipgloss.Width(s))) }
	for i := start; i < end; i++ {
		r := rows[i]
		marker, check := "   ", sDim.Render("○ ")
		if r.on {
			check = sOK.Render("✓ ")
		}
		title := ansi.Truncate(r.task.Title, titleW, "…")
		if i == m.ask.sel {
			marker, title = sBar.Render(" ┃ "), sSelected.Render(title)
		}
		row := marker + check + pad(title, titleW) + "  "
		if whenW > 0 {
			row += sTime.Render(pad(r.when, whenW)) + "  "
		}
		if r.repeats {
			row += sRecur.Render("↻ repeats") + "  "
		}
		if r.other != "" {
			row += r.other + "  "
		}
		row = ansi.Truncate(row+sDim.Render(r.change.Reason), w, "…")
		if i == m.ask.sel {
			row = m.highlight([]string{row}, true, w)[0]
		}
		lines = append(lines, row)
	}
	if more := len(rows) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	if repeating {
		lines = append(lines, sDim.Render("   ↻ a repeating task moves as a whole, so it starts unchecked"))
	}
	if m.ask.dropped > 0 {
		lines = append(lines, sDim.Render("   "+plural(m.ask.dropped, "suggestion")+" left out: otclip can't make it"))
	}
	if n := m.ask.request.LeftOut; n > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   %s had no room in the question", plural(n, "task"))))
	}
	if m.status != "" && m.statusErr {
		lines = append(lines, sErr.Render("✗  ")+m.status)
	} else if m.status != "" {
		lines = append(lines, sOK.Render("✓  ")+m.status)
	}
	if len(rows) == 0 {
		bottom = keyHint("e", "change the prompt") + "   " + keyHint("s", "save it") + "   " + keyHint("esc", "close")
		return strings.Join(append(lines, sDim.Italic(true).Render("   no changes suggested")), "\n"), bottom
	}
	bottom = keyHint("enter", "make "+plural(kept, "change")) + "   " + keyHint("space", "keep or leave out") + "   " +
		keyHint("e", "change the prompt") + "   " + keyHint("s", "save it") + "   " + keyHint("esc", "discard")
	return strings.Join(lines, "\n"), bottom
}
