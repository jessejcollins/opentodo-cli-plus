package tui

import (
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
)

// View renders the whole screen.
func (m Model) View() tea.View {
	header, details, footer := m.chrome()
	parts := []string{header, m.renderList(m.listHeight())}
	if m.timer.open && m.snap != nil {
		parts[1] = m.renderTimer(m.innerWidth(), m.listHeight())
	}
	if details != "" {
		parts = append(parts, details)
	}
	parts = append(parts, footer)

	v := tea.NewView(paint(sApp.Render(strings.Join(parts, "\n")), m.width))
	v.AltScreen = true
	if theme.painted() {
		// The terminal's own background and text color, for as long as
		// otclip runs, so the edges of the window match the theme.
		v.BackgroundColor, v.ForegroundColor = theme.Bg, theme.Fg
	}
	v.WindowTitle = fmt.Sprintf("otclip · %s (%d)", m.view, m.counts[m.view])
	if sv, ok := m.currentView(); ok {
		v.WindowTitle = fmt.Sprintf("otclip · %s (%d)", sv.Name, max(m.viewCount, 0))
	}
	if st := m.timerSession(); st.Underway() {
		v.WindowTitle = runClock(st, m.opt.Session.Now()) + " · otclip"
	}
	return v
}

// chrome renders everything around the list; listHeight measures it.
func (m Model) chrome() (header, details, footer string) {
	w := m.innerWidth()
	header = m.renderHeader(w)
	if m.details && !m.timer.open {
		if t, ok := m.selected(); ok {
			details = m.renderDetails(t, w)
		}
	}
	footer = m.renderFooter(w)
	return
}

func (m Model) innerWidth() int { return max(20, m.width-2*padX) }

func (m Model) listHeight() int {
	header, details, footer := m.chrome()
	used := sApp.GetPaddingTop() + lipgloss.Height(header) + lipgloss.Height(footer)
	if details != "" {
		used += lipgloss.Height(details)
	}
	return max(1, m.height-used)
}

// rowHeight is how many screen lines line i takes. In the roomy layout a
// task has a second line for its project and labels, and a group title has
// a blank line under it.
func (m Model) rowHeight(i int) int {
	if m.compact {
		return 1
	}
	switch m.lines[i].kind {
	case lineHeader:
		return 2
	case lineTask:
		return 2
	}
	return 1
}

func (m Model) heightOf(from, to int) int {
	h := 0
	for i := max(from, 0); i < min(to, len(m.lines)); i++ {
		h += m.rowHeight(i)
	}
	return h
}

func (m *Model) ensureVisible() {
	if m.cursor < 0 || len(m.lines) == 0 {
		m.top = 0
		return
	}
	lh := m.listHeight()
	target := m.cursor
	// Keep a group's title in sight when its first task is selected.
	for target > 0 && m.lines[target-1].kind != lineTask && m.cursor-target < 2 {
		target--
	}
	if target < m.top {
		m.top = target
	}
	for m.top < m.cursor && m.heightOf(m.top, m.cursor+1) > lh {
		m.top++
	}
	// Don't leave the bottom of the screen empty after scrolling back.
	for m.top > 0 && m.heightOf(m.top-1, len(m.lines)) <= lh {
		m.top--
	}
}

func (m Model) renderHeader(w int) string {
	left := sBrand.Render("◆ OpenTodo") + "    "
	for v := viewKind(0); v < numViews; v++ {
		count := ""
		if m.snap != nil {
			count = " " + sCount.Render(fmt.Sprint(m.counts[v]))
		}
		if v == m.view && !m.searchOn && !m.viewOn && len(m.sub) == 0 && !m.timer.open {
			left += sTabActive.Render(v.String()) + count + "    "
		} else {
			left += sTab.Render(v.String()) + count + "    "
		}
	}
	if m.searchOn {
		st := sTabActive
		if len(m.sub) > 0 || m.timer.open {
			st = sTab
		}
		left += st.Render("Search")
		if m.snap != nil {
			left += " " + sCount.Render(fmt.Sprint(len(m.searchResults())))
		}
		left += "    "
	}
	if v, ok := m.currentView(); ok {
		st := sTabActive
		if len(m.sub) > 0 || m.timer.open {
			st = sTab
		}
		left += st.Render(ansi.Truncate(v.Name, 28, "…"))
		if m.viewCount >= 0 {
			left += " " + sCount.Render(fmt.Sprint(m.viewCount))
		}
		left += "    "
	}
	// The subtask view: the way in, one step per →.
	for i, lv := range m.sub {
		st := sTab
		if i == len(m.sub)-1 && !m.timer.open {
			st = sTabActive
		}
		left += sDim.Render("›") + st.Render(ansi.Truncate(m.byID[lv.parentID].Title, 24, "…")) + " "
	}
	if len(m.sub) > 0 {
		left += "   "
	}
	if m.timer.open {
		left += sTabActive.Render("Focus") + "    "
	}
	var right []string
	if m.loading || m.inflight > 0 || m.timer.busy {
		right = append(right, m.spin.View())
	}
	pill := m.timerPill()
	if pill != "" {
		right = append(right, pill)
	}
	if m.newVersion != "" {
		right = append(right, sOK.Render("↑ "+m.newVersion+" available"))
	}
	if m.st != nil && m.st.Encrypted() {
		right = append(right, sDim.Render("🔒 encrypted"))
	}
	if m.opt.ServerHost != "" {
		right = append(right, sDim.Render(m.opt.ServerHost))
	}
	r := strings.Join(right, sDim.Render("  ·  "))
	if pill != "" && lipgloss.Width(left)+lipgloss.Width(r) >= w {
		r = pill // the rest can be missed
	}
	line := ansi.Truncate(left, w, "…")
	if gap := w - lipgloss.Width(left) - lipgloss.Width(r); gap >= 1 {
		line = left + strings.Repeat(" ", gap) + r
	}
	return line + "\n" + sRule.Render(strings.Repeat("─", w)) + "\n"
}

func (m Model) renderList(height int) string {
	if m.snap == nil {
		msg := "Loading tasks…"
		if !m.loading && m.status != "" {
			msg = "Couldn't load tasks. Press " + keyName(m.keys.Refresh) + " to retry."
		}
		return padLines(sEmpty.Render(m.spin.View()+" "+msg), height)
	}
	w := m.innerWidth()
	var out []string
	i := m.top
	for ; i < len(m.lines) && len(out) < height; i++ {
		out = append(out, m.renderRow(i, w)...)
	}
	more := i < len(m.lines) || len(out) > height
	if len(out) > height {
		out = out[:height]
	}
	if m.top > 0 && len(out) > 0 {
		out[0] = overlayRight(out[0], sDim.Render("↑ more"), w)
	}
	if more && len(out) > 0 {
		out[len(out)-1] = overlayRight(out[len(out)-1], sDim.Render("↓ more"), w)
	}
	return padLines(strings.Join(out, "\n"), height)
}

// renderRow renders line i as exactly rowHeight(i) screen lines.
func (m Model) renderRow(i, w int) []string {
	l := m.lines[i]
	var out []string
	switch l.kind {
	case lineBlank:
		out = []string{""}
	case lineNote:
		out = []string{sDim.Italic(true).Render(ansi.Truncate(strings.Repeat(" ", 4+m.markWidth())+l.text, w, "…"))}
	case lineHeader:
		st := sGroup
		switch {
		case agenda.IsOverdue(l.group), l.group == agenda.ViewKey+"earlier":
			st = sOverdue
		case l.group == agenda.FocusKey:
			st = sFocusHead
		}
		out = []string{st.Render(l.text) + "  " + sCount.Render(fmt.Sprint(l.count))}
	case lineTask:
		out = m.renderTask(l, i == m.cursor, w)
	}
	for len(out) < m.rowHeight(i) {
		out = append(out, "")
	}
	return out
}

// maxRuleWidth is the most of a repeat rule a row shows; the details show
// it all.
const maxRuleWidth = 24

// prioMark is what stands before an open task's title: a circle in its
// priority's color, or p1 to p4 with the accessibility setting on, for who
// can't tell the colors apart.
func (m Model) prioMark(t api.Task) string {
	p := clampPrio(t.Priority)
	if m.accessible {
		return prioColor[p].Render(fmt.Sprintf("p%d", p))
	}
	return prioColor[p].Render("○")
}

// markWidth is how wide the marks before the titles are.
func (m Model) markWidth() int {
	if m.accessible {
		return len("p1")
	}
	return 1
}

// padMark makes a mark (✓, ●, ✗, or prioMark's) as wide as the others, so
// that the titles line up.
func (m Model) padMark(mark string) string {
	return mark + strings.Repeat(" ", max(0, m.markWidth()-lipgloss.Width(mark)))
}

func (m Model) renderTask(l line, selected bool, w int) []string {
	t := l.task
	now := m.today()
	today := now.Format(time.DateOnly)
	pr, pending := m.pending[t.ID]
	kind := effect(-1) // nothing on its way
	if pending {
		kind = pr.kind
	}

	bar := "  "
	if selected {
		bar = sBar.Render("┃") + " "
	}
	box := m.prioMark(t)
	done := t.CompletedAt != nil
	switch {
	case kind == effDelete:
		box = sGone.UnsetStrikethrough().Render("✗")
	case kind == effReopen: // open again, whatever it still says
	case done, kind == effDone:
		box = sOK.Render("✓")
	}
	if m.marks.on[t.ID] && !pending {
		box = sBar.Render("●")
	}
	box = m.padMark(box)

	// When: on the title line, at the right; the repeat marker leads, with
	// the rule after it ("↻ every day") while the title still fits. Then how
	// long it takes, and the day and time.
	var when []string
	if pending {
		when = append(when, m.effectLabel(pr))
	}
	recur := -1 // where the repeat marker is in when
	switch {
	case t.IsSeries():
		recur = len(when)
		when = append(when, sRecur.Render("↻"))
	case t.IsOccurrenceRecord():
		when = append(when, sRecur.Render("↻¹")) // one occurrence, on its own
	}
	if clock := m.taskClock(t); clock != "" {
		when = append(when, clock)
	}
	if t.Estimate != nil && *t.Estimate > 0 {
		when = append(when, sDim.Render("◷ "+formatMinutes(*t.Estimate)))
	}
	switch {
	case t.Due == nil:
	case agenda.IsOverdue(l.group):
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case l.group == agenda.FocusKey && t.Due.Date < today:
		// The focus can hold a task of any day: say when it is due.
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case l.group == agenda.FocusKey && t.Due.Date > today:
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	case l.group == agenda.FocusKey && m.view == viewUpcoming:
		when = append(when, sDim.Render("today")) // Upcoming lists no other day of today
	case l.group == agenda.SearchKey && t.Due.Date < today:
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case l.group == agenda.SearchKey:
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	case agenda.IsInboxGroup(l.group) && t.Due.Date < today:
		// Only a subtask has a date here, under a parent that has none.
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case agenda.IsInboxGroup(l.group):
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	case agenda.ViewGroupDate(l.group) == t.Due.Date:
		// A view grouped by due date: the group's title says the day.
	case agenda.IsViewGroup(l.group) && t.Due.Date < today && !done:
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case agenda.IsViewGroup(l.group):
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	case agenda.IsByDay(l.group) && agenda.ByDayDate(l.group, now) != t.Due.Date:
		// Under today for its deadline: say when it is due.
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	case l.group == groupSubOpen && t.Due.Date < today:
		when = append(when, sLate.Render(shortDate(t.Due.Date, now)))
	case isSubGroup(l.group):
		when = append(when, sDim.Render(shortDate(t.Due.Date, now)))
	}
	if t.Due != nil && t.Due.Time != "" {
		when = append(when, sTime.Render(t.Due.Time))
	}

	// What: project, labels, deadline and energy, under the title. In the
	// Inbox, where no task has a project, how long it has waited.
	var what []string
	if agenda.IsInboxGroup(l.group) && t.CreatedAt > 0 {
		what = append(what, sDim.Render(addedAgo(t.CreatedAt, now)))
	}
	// A project's own list names the project in its header, not on each row.
	inProject := strings.HasPrefix(l.group, agenda.ProjectKey)
	if t.ProjectID != nil && m.snap != nil && !inProject {
		if p, ok := m.snap.Projects[*t.ProjectID]; ok && p.Name != "" {
			what = append(what, sProject.Render("#"+p.Name))
		}
	}
	// Nor does it group by section, as it goes by day: each row names its own.
	if inProject && t.SectionID != nil && m.snap != nil {
		if sec, ok := m.snap.Sections[*t.SectionID]; ok && sec.Deleted == nil && sec.Name != "" {
			what = append(what, sProject.Render("§ "+sec.Name))
		}
	}
	if m.snap != nil {
		for _, id := range t.Labels {
			if lb, ok := m.snap.Labels[id]; ok {
				what = append(what, sLabel.Render("@"+lb.Name))
			}
		}
	}
	if t.Deadline != nil && *t.Deadline != "" {
		st := sDim
		if *t.Deadline <= today {
			st = sLate
		}
		what = append(what, st.Render("⚑ due "+shortDate(*t.Deadline, now)))
	}
	if e := energyOf(t); e != "" {
		what = append(what, energyMark(e))
	}
	if t.Evening && !agenda.IsEvening(l.group) {
		what = append(what, sDim.Render("☾ evening")) // This Evening names it
	}
	if isSomeday(t) && !strings.HasPrefix(l.group, agenda.SomedayKey) { // Someday names it
		what = append(what, sDim.Render("◌ someday"))
	}
	if pr, ok := m.progress[t.ID]; ok {
		ring := progressRing(pr)
		if reopensSubtasks(t) {
			ring += sRecur.Render(" ↻") // they open again when it repeats
		}
		what = append(what, ring)
	}
	if strings.TrimSpace(t.Description) != "" {
		what = append(what, sDim.Render("≡")) // it has notes: enter shows them
	}
	if p, ok := m.parentOf(t); ok && l.depth == 0 && !isSubGroup(l.group) {
		// Listed away from its parent: say whose subtask it is.
		what = append(what, sDim.Render("↳ "+ansi.Truncate(p.Title, 30, "…")))
	}

	prefix := bar + strings.Repeat("   ", min(l.depth, 4)) + box + "  "
	if recur >= 0 {
		withRule := slices.Clone(when)
		withRule[recur] = sRecur.Render("↻ " + ansi.Truncate(strings.Join(strings.Fields(*t.Recurrence), " "), maxRuleWidth, "…"))
		room := w - lipgloss.Width(prefix) - lipgloss.Width(strings.Join(withRule, "  ")) - 3
		if m.compact {
			room -= lipgloss.Width(strings.Join(what, " ")) + 2
		}
		if room >= min(lipgloss.Width(t.Title), 20) {
			when = withRule
		}
	}
	right := strings.Join(when, "  ")
	style := func(title string) string {
		switch {
		case kind == effDelete:
			return sGone.Render(title)
		case kind == effMove:
			return sMoving.Render(title)
		case kind == effDone, done && !selected && kind != effReopen:
			return sDone.Render(title)
		case selected:
			return sSelected.Render(title)
		}
		return title
	}

	if m.compact {
		meta := strings.TrimSpace(right + "  " + strings.Join(what, " "))
		suffix := "  " + meta
		avail := w - lipgloss.Width(prefix) - lipgloss.Width(suffix)
		if avail < 12 {
			suffix, avail = "", w-lipgloss.Width(prefix)
		}
		return m.highlight([]string{prefix + style(ansi.Truncate(t.Title, max(1, avail), "…")) + suffix}, selected, w)
	}

	avail := w - lipgloss.Width(prefix) - lipgloss.Width(right) - 3
	first := prefix + style(ansi.Truncate(t.Title, max(8, avail), "…"))
	if right != "" {
		first = overlayRight(first, right, w)
	}
	indent := strings.Repeat(" ", lipgloss.Width(prefix))
	if selected {
		indent = sBar.Render("┃") + strings.Repeat(" ", lipgloss.Width(prefix)-1)
	}
	if len(what) == 0 && !inProject {
		what = []string{sDim.Render("Inbox")}
	}
	second := indent + ansi.Truncate(strings.Join(what, " "), max(1, w-lipgloss.Width(indent)), "…")
	return m.highlight([]string{first, second}, selected, w)
}

// highlight gives the selected task's lines a background across the full
// width. The lines are already styled, so the background is set again after
// every reset inside them.
func (m Model) highlight(lines []string, selected bool, w int) []string {
	if !selected {
		return lines
	}
	bg := selection
	if m.lightBg {
		bg = selectionOnLight
	}
	on := ansi.Style{}.BackgroundColor(bg).String()
	keep := strings.NewReplacer("\x1b[0m", "\x1b[0m"+on, "\x1b[m", "\x1b[m"+on, "\x1b[49m", on)
	out := make([]string, len(lines))
	for i, l := range lines {
		if pad := w - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		out[i] = on + keep.Replace(l) + "\x1b[0m"
	}
	return out
}

// progressRing is a task's subtask progress, “◔ 1/3”, with a ring that fills
// as OpenTodo's does.
func progressRing(p agenda.Progress) string {
	ring := "○"
	switch {
	case p.Total > 0 && p.Done >= p.Total:
		return sOK.Render(fmt.Sprintf("● %d/%d", p.Done, p.Total))
	case 2*p.Done >= p.Total && p.Done > 0:
		ring = "◑"
	case p.Done > 0:
		ring = "◔"
	}
	return sDim.Render(fmt.Sprintf("%s %d/%d", ring, p.Done, p.Total))
}

// parentOf returns t's parent when it has one that isn't deleted.
func (m Model) parentOf(t api.Task) (api.Task, bool) {
	if t.ParentID == nil || *t.ParentID == "" {
		return api.Task{}, false
	}
	p, ok := m.byID[*t.ParentID]
	return p, ok && p.DeletedAt == nil
}

// occurrenceNote describes an occurrence record in its details: it is one
// occurrence alone, the day it stands for when it was moved, and how the
// series repeats.
func (m Model) occurrenceNote(t api.Task) string {
	note := "this occurrence only"
	if d := t.OccurrenceDate; d != nil && (t.Due == nil || t.Due.Date != *d) {
		day := agenda.DayTitle(*d, m.today())
		if i := strings.Index(day, " · "); i > 0 {
			day = day[i+len(" · "):] // the date, not "Tomorrow"
		}
		note += ", moved from " + day
	}
	if s, ok := m.byID[*t.SeriesID]; ok && s.IsSeries() && s.DeletedAt == nil {
		note += " · the series repeats " + *s.Recurrence
	}
	return note
}

func (m Model) renderDetails(t api.Task, w int) string {
	now := m.today()
	inner := max(10, w-4)
	rows := []string{sSelected.Render(ansi.Truncate(t.Title, inner, "…"))}
	add := func(k, v string) {
		if v != "" {
			rows = append(rows, sKey.Render(k)+ansi.Truncate(v, max(1, inner-10), "…"))
		}
	}
	if t.Due != nil {
		v := agenda.DayTitle(t.Due.Date, now)
		if t.Due.Time != "" {
			v += " at " + t.Due.Time
			if t.Due.TZ != "" {
				v += " (" + t.Due.TZ + ")"
			}
		}
		if t.Evening {
			v += " · this evening"
		}
		add("Due", v)
	} else if t.Evening {
		add("Due", "this evening, once it has a date")
	}
	if t.Deadline != nil {
		add("Deadline", agenda.DayTitle(*t.Deadline, now))
	}
	if isSomeday(t) {
		add("Start", "Someday: "+keyName(m.keys.Someday)+" brings it back")
	} else if t.Start != nil && *t.Start != "" {
		add("Start", agenda.DayTitle(*t.Start, now))
	}
	if t.IsSeries() {
		add("Repeats", *t.Recurrence)
	} else if t.IsOccurrenceRecord() {
		add("Repeats", m.occurrenceNote(t))
	}
	add("Project", m.projectName(t.ProjectID))
	if m.snap != nil && len(t.Labels) > 0 {
		var ls []string
		for _, id := range t.Labels {
			if lb, ok := m.snap.Labels[id]; ok {
				ls = append(ls, "@"+lb.Name)
			}
		}
		add("Labels", strings.Join(ls, " "))
	}
	add("Priority", fmt.Sprintf("p%d", clampPrio(t.Priority)))
	if t.Estimate != nil {
		add("Estimate", formatMinutes(*t.Estimate))
	}
	add("Energy", energyOf(t))
	if p, ok := m.parentOf(t); ok {
		v := p.Title
		if p.CompletedAt != nil {
			v += sDim.Render("  (completed)")
		}
		add("Parent", v)
	}
	if pr, ok := m.progress[t.ID]; ok && m.snap != nil {
		hint := "   " + keyName(m.keys.Subtasks) + " opens them · " + keyName(m.keys.AddSubtask) + " adds one"
		if len(m.sub) > 0 {
			hint = "   " + keyName(m.keys.Subtasks) + " opens them"
		}
		add("Subtasks", fmt.Sprintf("%d of %d done", pr.Done, pr.Total)+sDim.Render(hint))
		if canReopenSubtasks(t) {
			v, does := "subtasks stay done", "reopens them each time"
			if t.ReopenSubtasks {
				v, does = "subtasks reopen", "leaves them done"
			}
			if m.keys.ReopenSubtasks.Enabled() && t.CompletedAt == nil {
				v += sDim.Render("   " + keyName(m.keys.ReopenSubtasks) + " " + does)
			}
			add("On repeat", v)
		}
		const shown = 6
		subs := agenda.Children(m.snap.Tasks, t.ID)
		for i, c := range subs {
			if i == shown {
				rows = append(rows, strings.Repeat(" ", 10)+sDim.Render(fmt.Sprintf("… and %d more", len(subs)-shown)))
				break
			}
			mark, title := m.prioMark(c), c.Title
			if c.CompletedAt != nil {
				mark, title = sOK.Render("✓"), sDim.Render(c.Title)
			}
			if _, ok := m.progress[c.ID]; ok {
				title += "  " + progressRing(m.progress[c.ID])
			}
			rows = append(rows, strings.Repeat(" ", 10)+m.padMark(mark)+" "+ansi.Truncate(title, max(1, inner-11-m.markWidth()), "…"))
		}
	}
	if d := strings.TrimSpace(t.Description); d != "" {
		wrapped := lipgloss.NewStyle().Width(inner).Render(d)
		ls := strings.Split(wrapped, "\n")
		if len(ls) > 8 {
			ls = append(ls[:8], sDim.Render("…"))
		}
		rows = append(rows, "", strings.Join(ls, "\n"))
	}
	return sDetails.Width(w).Render(strings.Join(rows, "\n"))
}

// projectName is a project's name, or "Inbox" for none.
func (m Model) projectName(id *string) string {
	if id != nil && m.snap != nil {
		if p, ok := m.snap.Projects[*id]; ok {
			return "#" + p.Name
		}
	}
	return "Inbox"
}

func (m Model) renderFooter(w int) string {
	rule := sRule.Render(strings.Repeat("─", w))
	var top, bottom string
	switch m.mode {
	case modeAskConsent, modePrompts, modeDeletePrompt, modePrompt, modePromptName, modeAsking, modePlan:
		top, bottom = m.renderAsk(w)
	case modeAdd, modeAddSubtask:
		top = sPrompt.Render("+ New task  ") + m.input.View()
		hint := keyHint("enter", "add") + "   " + keyHint("esc", "cancel")
		var place placeDefaults
		if m.mode == modeAdd {
			place = m.placeDefaults()
		}
		switch {
		case m.mode == modeAddSubtask:
			top = sPrompt.Render("+ Subtask of "+quote(m.target)+"  ") + m.input.View()
			hint += sDim.Render("    in " + m.projectName(m.target.ProjectID) + ", no date unless you type one")
		case place.hint() != "":
			hint += sDim.Render("    " + place.hint())
		case m.viewOn:
			hint += sDim.Render("    it is listed here only if it matches the view")
		case m.view == viewToday:
			hint += sDim.Render("    no date → today")
		case m.view == viewInbox:
			hint += sDim.Render("    stays here unless you type a date or a #project")
		}
		if !m.opt.ServerQuickAdd {
			hint += sDim.Render("  ·  parsed on this machine")
		}
		bottom = hint
		if sugs := m.renderSuggestions(w); sugs != "" {
			top += "\n" + sugs
		}
		// What the task gets from the list it is added in shows from the
		// start, next to what is typed.
		var p previewState
		if m.preview != nil {
			p = *m.preview
		}
		p.chips = append(slices.Clone(p.chips), place.apply(&p.draft.Fields)...)
		if m.preview != nil || len(p.chips) > 0 {
			top += "\n" + previewLine(p, p.draft.Title)
		}
		if h, ok := m.suggestionHint(); ok {
			bottom = h
		}
	case modeMove:
		top = sPrompt.Render("→ Move "+m.targetName()+" to  ") + m.input.View()
		// How the typed day and time read. A day left to the server's
		// parser ("next week") has no preview, and neither does a time for
		// several tasks, which keep their own days.
		if w, ok := agenda.ParseWhen(m.input.Value(), m.today()); ok && w.Rest == "" && (len(m.targets) == 1 || w.Date != "") {
			due := m.dueAfter(m.target, w)
			when := agenda.DayTitle(due.Date, m.today())
			switch {
			case len(m.targets) > 1 && w.Time == "" && !w.NoTime:
				when += ", each at the time it has"
			case due.Time != "":
				when += " at " + due.Time
			case w.NoTime:
				when += ", with no time"
			}
			top += "\n" + sDim.Render("→ ") + when
		}
		bottom = keyHint("enter", "move") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    a repeating task moves as a whole, and repeats from there")
	case modeEstimate:
		top = sPrompt.Render("◷ Estimate of "+m.targetName()+"  ") + m.input.View()
		// How the typed length reads, or why it can't be saved.
		if v := strings.TrimSpace(m.input.Value()); v != "" {
			switch minutes, clear, err := parseEstimate(v); {
			case err != nil:
				top += "\n" + sDim.Render("→ "+err.Error())
			case clear:
				top += "\n" + sDim.Render("→ ") + "no estimate"
			default:
				top += "\n" + sDim.Render("→ ") + formatMinutes(minutes)
			}
		}
		bottom = keyHint("enter", "save") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    minutes or hours: 45, 30m, 2h, 1h30, 1.5h · none removes it")
	case modeDeadline:
		is := " is due by  "
		if len(m.targets) > 1 {
			is = " are due by  "
		}
		top = sPrompt.Render("⚑ "+m.targetName()+is) + m.input.View()
		// How the typed day reads, or why it can't be saved.
		if v := strings.TrimSpace(m.input.Value()); v != "" {
			switch date, clear, err := parseDeadline(v, m.today()); {
			case err != nil:
				top += "\n" + sDim.Render("→ "+err.Error())
			case clear:
				top += "\n" + sDim.Render("→ ") + "no deadline"
			default:
				top += "\n" + sDim.Render("→ ") + agenda.DayTitle(date, m.today())
			}
		}
		hint := "    the day it must be done by · its date stays as it is"
		if d := deadlineOf(m.target); d != "" && len(m.targets) == 1 {
			hint = "    now " + agenda.DayTitle(d, m.today()) + " · none removes it"
		}
		bottom = keyHint("enter", "save") + "   " + keyHint("esc", "cancel") + sDim.Render(hint)
	case modeEdit:
		top = sPrompt.Render("✎ Edit  ") + m.input.View()
		if sugs := m.renderSuggestions(w); sugs != "" {
			top += "\n" + sugs
		}
		// What the line changes, once it differs from the title. With no
		// title left, the title stays.
		if p := m.preview; p != nil && p.line != m.target.Title {
			title := p.draft.Title
			if strings.TrimSpace(title) == "" {
				title = m.target.Title
			}
			top += "\n" + previewLine(*p, title)
		}
		hint := "    a date, p1, #project, @label… change those too"
		if !m.opt.ServerQuickAdd {
			hint += "  ·  parsed on this machine"
		}
		bottom = keyHint("enter", "save") + "   " + keyHint("esc", "cancel") + sDim.Render(hint)
		if h, ok := m.suggestionHint(); ok {
			bottom = h
		}
	case modeNotes:
		top = sPrompt.Render("✎ Notes of "+quote(m.target)) + "\n" + m.notes.View()
		// Offer a new-line key this terminal can send: shift+enter where it
		// is told apart from enter, else alt+enter. ctrl+j also works, but
		// some terminals keep it for themselves (VS Code hides its panel).
		newLine := keyHint("alt+enter", "new line") + sDim.Render(" (or ctrl+j)")
		if m.shiftEnter {
			newLine = keyHint("shift+enter", "new line")
		}
		bottom = keyHint("enter", "save") + "   " + newLine + "   " + keyHint("esc", "cancel") +
			sDim.Render("    saving them empty removes the notes")
	case modeSearch:
		top = sPrompt.Render("/ Search  ") + m.input.View()
		if hint := m.searchHint(); hint != "" {
			top += "\n" + strings.Repeat(" ", lipgloss.Width("/ Search  ")) + hint
		}
		bottom = keyHint("enter", "keep results") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    open tasks, by name, @label or #project")
	case modePickLabel:
		top = m.renderLabelPicker(w)
		bottom = keyHint("enter", "add or remove") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    a name no label has creates one")
	case modePickView:
		top = m.renderViewPicker(w)
		hint := "    type to filter · views are made in OpenTodo"
		if m.pickKind != "" {
			hint = "    type to filter"
		}
		bottom = keyHint("enter", "open") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "cancel") + sDim.Render(hint)
	case modePickEnergy:
		top = m.renderEnergyPicker(w)
		bottom = keyHint("enter", "set") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    or press a level’s letter")
	case modeSettings:
		top = m.renderSettings(w)
		bottom = keyHint("enter", "change") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "close")
	case modeTimerLength:
		top, bottom = m.renderTimerLength()
	case modeTimerSettings:
		top = m.renderTimerSettings(w)
		bottom = keyHint("enter", "change") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "back") +
			sDim.Render("    kept in OpenTodo, for all your devices")
	case modeTimerValue:
		top = m.renderTimerSettings(w)
		bottom = keyHint("enter", "save") + "   " + keyHint("esc", "cancel") + "    " + m.timerValueHint()
	case modeShortcuts:
		top = m.renderShortcuts(w)
		bottom = wrapHints([]string{keyHint("enter", "change"), keyHint("+", "add a key"), keyHint("ctrl+r", "its own key again"),
			keyHint("↑↓", "choose"), keyHint("esc", "back")}, w)
	case modeShortcutKey:
		top = m.renderShortcuts(w)
		bottom = keyHint("esc", "cancel") + sDim.Render("    any other key becomes the shortcut")
		if m.shortKey != "" {
			bottom = keyHint("enter", "use it") + "   " + keyHint("esc", "cancel") + sDim.Render("    or press another key")
		}
	case modePickModel, modePickEffort:
		top = m.renderAskPicker(w)
		bottom = keyHint("enter", "use it") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "back")
		if m.mode == modePickModel {
			bottom += sDim.Render("    or type a model's full name")
		}
	case modePickTheme:
		top = m.renderThemePicker(w)
		bottom = keyHint("enter", "use it") + "   " + keyHint("↑↓", "try one") + "   " + keyHint("esc", "back") +
			sDim.Render("    type to filter")
	case modePickProject:
		top = m.renderPicker(w)
		bottom = keyHint("enter", "move") + "   " + keyHint("↑↓", "choose") + "   " + keyHint("esc", "cancel") +
			sDim.Render("    type to filter")
	case modeConfirmDelete:
		what, n := m.targetName(), 0
		for _, t := range m.targets {
			n += len(m.snap.Descendants(t.ID))
		}
		switch {
		case n > 0 && len(m.targets) > 1:
			what += " and their " + plural(n, "subtask")
		case n > 0:
			what += " and its " + plural(n, "subtask")
		}
		top = sErr.Render("Delete " + what + "?")
		bottom = keyHint("y", "delete") + "   " + keyHint("any other key", "cancel")
	case modeGo:
		k := m.keys
		top = sPrompt.Render("g  ") + "Go to…"
		var hints []string
		for _, b := range append(k.goPlaces(), k.GoSettings) {
			hints = append(hints, keyHint(b.Keys()[0], b.Help().Desc))
		}
		hints = append(hints, keyHint(k.Go.Keys()[0], "top of the list"), keyHint("esc", "cancel"))
		bottom = wrapHints(hints, w)
	case modePriority:
		top = sPrompt.Render("p  ") + "Priority of " + m.targetName()
		var hints []string
		for p := 1; p <= 4; p++ {
			hints = append(hints, prioKeycap(p)+" "+sKeyDesc.Render(fmt.Sprintf("p%d", p)))
		}
		bottom = strings.Join(append(hints, keyHint("esc", "cancel")), "   ")
	case modeConfirmQuit:
		top = sPrompt.Render("Quit otclip?")
		if st := m.timerSession(); st.Underway() {
			top += sDim.Render("  Your focus session goes on in OpenTodo.")
		}
		yes := m.keys.quitYes()
		for i, k := range yes {
			yes[i] = keyLabel(k)
		}
		bottom = keyHints(strings.Join(yes, " "), "yes") + "   " + keyHints("n esc", "no")
	case modeConfirmUpdate:
		top = sPrompt.Render("↑  ") + "otclip " + m.newVersion + " is available"
		if m.opt.Version != "" {
			top += " (this is " + m.opt.Version + ")"
		}
		top += ". Update now?"
		bottom = keyHint("y", "update and restart otclip") + "   " + keyHint("any other key", "not now")
	case modeConfirmTooFar:
		top = sErr.Render("!  ") + m.tooFarPrompt() + "\n" + sDim.Render("   "+tooFarWhy)
		yes := "skip anyway"
		if m.farCompleting {
			yes = "complete anyway"
		}
		bottom = keyHint("y", yes) + "   " + keyHint("any other key", "cancel")
	case modeConfirmParent:
		top = sOK.Render("✓  ") + "All subtasks done. Complete " + quote(m.target) + " too?"
		bottom = keyHint("enter", "complete") + "   " + keyHint("any other key", "keep it open")
	default:
		switch {
		case m.status != "" && m.statusErr:
			top = sErr.Render("✗  ") + wrapError(m.status, w-3)
		case m.status != "":
			top = sOK.Render("✓  ") + m.status
		}
		if m.mode == modeTimer {
			bottom = wrapHints(m.timerHints(), w)
		} else if m.showHelp {
			bottom = m.renderFullHelp(w)
		} else {
			bottom = m.renderShortHelp(w)
		}
	}
	lines := strings.Split(top, "\n")
	for i := range lines {
		// Inputs pad themselves with spaces; cutting those needs no "…".
		lines[i] = ansi.Truncate(lines[i], w, "")
	}
	return rule + "\n" + strings.Join(lines, "\n") + "\n\n" + bottom
}

// maxErrorLines is how much of the screen an error may take.
const maxErrorLines = 3

// wrapError breaks an error that is wider than w into lines, as its end often
// says what went wrong. The lines after the first are indented under it.
func wrapError(msg string, w int) string {
	lines := strings.Split(ansi.Wrap(msg, max(w, 1), ""), "\n")
	if len(lines) > maxErrorLines {
		lines = lines[:maxErrorLines]
		lines[maxErrorLines-1] = ansi.Truncate(lines[maxErrorLines-1]+" …", max(w, 1), "…")
	}
	return strings.Join(lines, "\n   ")
}

// shortKeys shortens the keys of a binding's help, for the bar: ^K for ctrl+k.
func shortKeys(keys string) string {
	ks := strings.Fields(keys)
	for i, k := range ks {
		if c, ok := strings.CutPrefix(k, "ctrl+"); ok {
			if len(c) == 1 {
				c = strings.ToUpper(c)
			}
			ks[i] = "^" + c
		} else if k == "backspace" {
			ks[i] = "bksp"
		}
	}
	return strings.Join(ks, " ")
}

// wrapHints sets hints in a row, three spaces apart, onto as many lines of
// width w as they need.
func wrapHints(hints []string, w int) string {
	var lines []string
	cur := ""
	for _, h := range hints {
		switch {
		case cur == "":
			cur = h
		case lipgloss.Width(cur+"   "+h) > w:
			lines, cur = append(lines, cur), h
		default:
			cur += "   " + h
		}
	}
	return strings.Join(append(lines, cur), "\n")
}

// keyHint is a key and what it does.
func keyHint(k, desc string) string {
	return keycap(k) + " " + sKeyDesc.Render(desc)
}

// keyHints is keyHint for a shortcut that can have several keys.
func keyHints(keys, desc string) string {
	return keycaps(keys) + " " + sKeyDesc.Render(desc)
}

// renderShortHelp is the bottom bar: the keys that apply to the selected
// task, as many as fit, always ending with "? all keys" and "Q quit". To
// leave room for more keys, ctrl+z is written ^Z.
func (m Model) renderShortHelp(w int) string {
	k := m.activeKeys()
	const gap = "   "
	hint := func(b key.Binding) string {
		keys := b.Help().Key
		return keycapsIn(k.capStyle(keys), shortKeys(keys), capOr()) + " " + sKeyDesc.Render(b.Help().Desc)
	}
	last := hint(k.Quit)
	if k.Help.Enabled() {
		last = hint(k.Help) + gap + last
	}
	out := ""
	if n := len(m.marks.on); n > 0 {
		out = sPrompt.Render(fmt.Sprintf("● %d marked", n)) + gap
	}
	for _, b := range k.shortHelp() {
		if !b.Enabled() {
			continue
		}
		item := hint(b)
		if lipgloss.Width(out+item+gap+last) > w {
			break
		}
		out += item + gap
	}
	return out + last
}

// renderFullHelp lays the key sections out as columns, with otclip's version
// under them. On a narrower screen it closes up the columns, shortens the
// keys' names and drops the "or" between them to keep the columns on one row,
// before it settles for two.
func (m Model) renderFullHelp(w int) string {
	k := m.activeKeys()
	sections := k.fullHelp()
	full := func(keys string) string { return keycapsIn(k.capStyle(keys), keys, capOr()) }
	short := func(keys string) string { return keycapsIn(k.capStyle(keys), shortKeys(keys), capOr()) }
	tight := func(keys string) string { return keycapsIn(k.capStyle(keys), shortKeys(keys), " ") }
	help := ""
	for _, l := range []struct {
		caps func(string) string
		gap  int
	}{{full, 5}, {full, 3}, {short, 3}, {short, 2}, {tight, 3}, {tight, 2}, {tight, 1}} {
		help = helpColumns(sections, l.caps, l.gap)
		if lipgloss.Width(help) <= w {
			break
		}
	}
	if lipgloss.Width(help) > w {
		help = helpColumns(sections[:2], full, 5) + "\n\n" + helpColumns(sections[2:], full, 5)
	}
	// Where g goes, as keys: g i, g t…
	var places []string
	for _, b := range m.keys.goPlaces() {
		places = append(places, keyHint(b.Help().Key, b.Help().Desc))
	}
	help += "\n\n" + wrapHints(places, w)
	if m.opt.Version != "" {
		help += "\n\n" + sDim.Render("otclip "+m.opt.Version)
	}
	// The line above says which version this is.
	if notice := m.updateNotice(false); notice != "" {
		help += "\n" + sOK.Render("↑ ") + ansi.Truncate(notice, max(1, w-2), "…")
	}
	return help
}

// helpColumns sets sections side by side, gap columns apart, with each
// binding's keys as caps draws them. A shortcut without a key is left out.
func helpColumns(sections []helpSection, caps func(string) string, gap int) string {
	var cols []string
	for _, sec := range sections {
		keyW := 0
		sec.bindings = slices.DeleteFunc(slices.Clone(sec.bindings), func(b key.Binding) bool { return b.Help().Key == "" })
		for _, b := range sec.bindings {
			keyW = max(keyW, lipgloss.Width(caps(b.Help().Key)))
		}
		rows := []string{sHelpTitle.Render(sec.title)}
		for _, b := range sec.bindings {
			kc := caps(b.Help().Key)
			rows = append(rows, strings.Repeat(" ", keyW-lipgloss.Width(kc))+kc+" "+sKeyDesc.Render(b.Help().Desc))
		}
		if len(cols) > 0 {
			cols = append(cols, strings.Repeat(" ", gap))
		}
		cols = append(cols, lipgloss.JoinVertical(lipgloss.Left, rows...))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols...)
}

func padLines(s string, n int) string {
	if s == "" {
		return strings.Repeat("\n", max(0, n-1))
	}
	if have := lipgloss.Height(s); have < n {
		return s + strings.Repeat("\n", n-have)
	}
	return s
}

func overlayRight(s, tag string, w int) string {
	gap := w - lipgloss.Width(s) - lipgloss.Width(tag)
	if gap < 2 {
		return s
	}
	return s + strings.Repeat(" ", gap) + tag
}

// addedAgo says how long ago a task was added (created is Unix
// milliseconds), in days: "added today", "added 3 days ago".
func addedAgo(created int64, now time.Time) string {
	switch d := agenda.DaysBetween(time.UnixMilli(created).In(now.Location()), now); {
	case d <= 0:
		return "added today"
	case d == 1:
		return "added yesterday"
	default:
		return fmt.Sprintf("added %d days ago", d)
	}
}

func shortDate(date string, now time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, date, now.Location())
	if err != nil {
		return date
	}
	switch agenda.DaysBetween(now, d) {
	case 0:
		return "today"
	case -1:
		return "yesterday"
	case 1:
		return "tomorrow"
	}
	if d.Year() != now.Year() {
		return d.Format("Jan 2 2006")
	}
	return d.Format("Jan 2")
}

func formatMinutes(n int) string {
	if n < 60 {
		return fmt.Sprintf("%dm", n)
	}
	if n%60 == 0 {
		return fmt.Sprintf("%dh", n/60)
	}
	return fmt.Sprintf("%dh%02dm", n/60, n%60)
}

func clampPrio(p int) int {
	if p < 1 || p > 4 {
		return 4
	}
	return p
}

// previewLine is a parsed quick-add line as the prompt shows it: the title,
// then a chip for each thing it sets.
func previewLine(p previewState, title string) string {
	var chips []string
	for _, c := range p.chips {
		st, ok := chipColor[c.Kind]
		if !ok {
			st = chipColor["unmatched"]
		}
		chips = append(chips, st.Render(c.Text))
	}
	line := sDim.Render("→ ") + title
	if len(chips) > 0 {
		if title != "" {
			line += "   "
		}
		line += strings.Join(chips, " ")
	}
	return line
}
