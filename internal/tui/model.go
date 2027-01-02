// Package tui is otclip's keyboard-driven terminal interface.
package tui

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
	"github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// Options configure the interface.
type Options struct {
	Store           *store.Store
	ServerHost      string
	UpcomingDays    int
	RefreshInterval time.Duration
	// ServerQuickAdd sends quick-add lines to the server's parser. Leave it
	// off for an encrypted account: the line is the task's plaintext title.
	ServerQuickAdd bool
	Warnings       []string
	Now            func() time.Time
	// Version is otclip's version, shown under the full help. Empty hides it.
	Version string
	// WeekStart is the first day of the week, for a saved view's "this week".
	WeekStart time.Weekday
	// CheckUpdate, when set, is asked for the version of a newer release
	// ("" when there is none): at startup, and again when the ? list opens,
	// at most once a minute. UpdateURL is where to get it.
	CheckUpdate func(ctx context.Context) (string, error)
	UpdateURL   string
	// OfferUpdate asks, when CheckUpdate finds a newer release, whether to
	// update now. A yes quits, and UpdateTo then gives the version to
	// install. Leave it off where otclip can't replace itself.
	OfferUpdate bool
	// NoSelfUpdate starts with the Self-update setting off: a newer release
	// is only announced, not offered, even where it could be.
	NoSelfUpdate bool
	// Theme is the id of the theme to start with; empty is the default.
	Theme string
	// Accessibility starts with the accessibility setting on: what color
	// alone shows is written out too.
	Accessibility bool
	// SaveSetting keeps a setting changed in the settings screen (its key
	// and value, a string or a bool, as the config file has them). nil keeps
	// it for this run only.
	SaveSetting func(key string, value any) error
	// Keys is the shortcuts given other keys, by name (see shortcuts.go).
	Keys map[string][]string
	// SaveKeys keeps the keys chosen for a shortcut in the settings screen;
	// nil keys are its own again. A nil SaveKeys keeps them for this run.
	SaveKeys func(name string, keys []string) error
	// Assistant is the AI tool that I asks; nil turns that off. AssistantOn
	// says the user has agreed before to send it the tasks.
	Assistant   assist.Tool
	AssistantOn bool
	// AssistantModel and AssistantEffort are the ones to ask with; empty is
	// the tool's own default.
	AssistantModel, AssistantEffort string
	// Session is the focus session that F starts and OpenTodo's apps share;
	// nil turns the focus timer off.
	Session *session.Session
	// EffectTime is how long a changed task's row shows the change at least
	// (a completion, a deletion) before the list is drawn again; a move shows
	// it for 5/3 as long. Zero redraws as soon as the server has answered.
	EffectTime time.Duration
}

type viewKind int

// The lists, in the order of their tabs. otclip opens on Today.
const (
	viewInbox viewKind = iota
	viewToday
	viewUpcoming
	numViews
)

func (v viewKind) String() string {
	switch v {
	case viewInbox:
		return "Inbox"
	case viewUpcoming:
		return "Upcoming"
	}
	return "Today"
}

type mode int

const (
	modeNormal mode = iota
	modeAdd
	modeMove
	modeEdit
	modeConfirmDelete
	modePickProject
	modeSearch
	modeAddSubtask
	modeConfirmParent
	modePickLabel
	modeNotes
	modePickView
	modePickEnergy
	modeEstimate
	modeDeadline
	modeSettings
	modePickTheme
	modePickModel    // the model that I asks
	modePickEffort   // and how much it thinks
	modeAskConsent   // I, the first time: whether to send the tasks at all
	modePrompts      // the favorite prompts
	modeDeletePrompt // whether to delete the one selected
	modePrompt       // a prompt being written
	modePromptName   // what to call it
	modeAsking       // waiting for the answer
	modePlan         // the changes suggested
	modeGo           // g was pressed: the next key says where to go
	modePriority     // p was pressed: the next key says which priority
	modeConfirmQuit
	modeShortcuts
	modeShortcutKey // the next key pressed becomes a shortcut's
	modeConfirmUpdate
	modeConfirmTooFar // c or K would put a task a day too far (see tooFar)
	modeTimer         // the Focus screen (see timer.go)
	modeTimerLength   // how long a Countdown takes
	modeTimerSettings
	modeTimerValue // one of its settings being typed
)

type lineKind int

const (
	lineTask lineKind = iota
	lineHeader
	lineBlank
	lineNote
)

type line struct {
	kind  lineKind
	text  string
	group string
	count int
	task  api.Task
	depth int // how far a subtask is nested under its parent in the group
}

type undoEntry struct {
	desc string
	run  func(ctx context.Context) error
}

type previewState struct {
	line  string
	draft store.Draft
	chips []api.QuickAddChip
	err   error
	// ruleDate is true when the due date is the repeat rule's, not typed.
	ruleDate bool
}

// Model is the Bubble Tea model.
type Model struct {
	opt   Options
	st    *store.Store
	keys  keyMap
	spin  spinner.Model
	input textinput.Model
	notes textarea.Model // the notes editor, for N
	// shiftEnter is whether the terminal tells shift+enter from enter (it
	// reported keyboard enhancements), so the notes editor can offer it.
	shiftEnter bool

	width, height int
	view          viewKind
	snap          *store.Snapshot
	lines         []line
	counts        [numViews]int
	cursor, top   int
	selID         string
	// wantSel is a task to select once it is listed, such as one just added,
	// which appears only after the reload. A key press drops it.
	wantSel string

	// Rebuilt with the lines: every task by id, and the subtask progress of
	// each task that has subtasks.
	byID     map[string]api.Task
	progress map[string]agenda.Progress

	// Today's focus, rebuilt with the lines: its ids in order and as a set.
	// focusOverride, while set, stands in for the snapshot's focus between
	// pressing f and the reload that follows the write.
	focus         []string
	focusSet      map[string]bool
	focusOverride []string
	hasOverride   bool

	// Search: while searchOn the list is the open tasks matching query,
	// whichever view is current. searchPrev is the selection to go back to.
	searchOn   bool
	query      string
	searchPrev string

	// A saved view: while viewOn the list is the view viewID, laid out as it
	// asks. viewPrev is the selection to go back to, viewCount the open
	// tasks it lists (-1 when its query can't be shown), and viewGone is set
	// when the view shown was deleted.
	viewOn    bool
	viewID    string
	viewPrev  string
	viewCount int
	viewGone  bool

	// sub, while not empty, shows a task's subtasks in place of the list
	// (→ opens it, ← goes back): one level per →, innermost last.
	sub []subLevel

	// newVersion is the newer release found, if any; updateChecked is when
	// the last check began.
	newVersion    string
	updateChecked time.Time
	// offerUpdate is set while the offer to update waits for the screen to
	// be free; updateTo is the version the user chose to update to.
	offerUpdate bool
	updateTo    string
	// datesAhead is what OpenTodo said of when series repeat next, by
	// repeatKey, and datesAsked what it is being asked (see repeats.go).
	datesAhead map[string]nextRepeat
	datesAsked map[string]bool

	// selfUpdate is the Self-update setting; updateAsked is set once the
	// offer has been made, so that each release is offered once.
	selfUpdate, updateAsked bool

	loading bool
	loadGen int
	// reloadQueued asks for another load after the one on its way.
	reloadQueued bool
	inflight     int // changes on their way to the server
	actions      int // how many there were so far
	pending      map[string]pendingRow
	// covered is the action of each row that was saved when the last load
	// began, by task, and loadActions how many actions there were then, or -1
	// when some were on their way. wake is when effectDoneMsg comes next.
	covered     map[string]int
	loadActions int
	wake        time.Time
	frame       int // advances with the spinner: row effects move with it

	ask   askState // see ask.go
	timer timerState
	marks marks
	batch *batch // while forEach collects the changes to several tasks

	mode    mode
	target  api.Task
	targets []api.Task // every task a prompt is about, target first
	// farCompleting says whether modeConfirmTooFar asks about c (else K).
	farCompleting bool
	picks         []pick // projects offered by m, or labels by L
	pickKind      string // what the view picker offers: saved views (""), built-in ones, labels or projects
	pickSel       int
	preview       *previewState
	previewSeq    int
	// The suggestions under the add or edit line (see suggest.go): the one
	// chosen, and the word esc hid them for.
	sugSel    int
	sugHidden sugToken

	// The settings screen: the row selected in it, the theme in use (as
	// saved), and while themes are being tried the one to go back to.
	settingSel  int
	themeID     string
	themeBefore string
	// accessible writes out what color alone shows: a task's priority is
	// p1 to p4 instead of a circle.
	accessible bool

	// The shortcuts given other keys, and the screen that changes them: the
	// shortcut selected, whether the key pressed is added to its others, a
	// key waiting to be taken from another shortcut, and what there is to
	// say under the list.
	custom      map[string][]string
	shortSel    int
	shortAdd    bool
	shortKey    string
	shortNote   string
	shortNoteNo bool // the note says no

	details   bool
	compact   bool
	lightBg   bool // the terminal reported a light background
	showHelp  bool
	undo      []undoEntry
	redo      []redoEntry // what was undone, until the next change
	status    string
	statusErr bool
	statusSeq int
}

// New returns the initial model.
func New(opt Options) Model {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.UpcomingDays <= 0 {
		opt.UpcomingDays = 14
	}
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 2000
	m := Model{
		opt:     opt,
		st:      opt.Store,
		keys:    newKeyMap(),
		view:    viewToday,
		spin:    spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(lipgloss.NewStyle().Foreground(cMagenta))),
		input:   ti,
		notes:   newNotesEditor(),
		pending: map[string]pendingRow{},
		width:   80,
		height:  24,
		loading: true,
		loadGen: 1, // Init's load

		datesAhead: map[string]nextRepeat{},
		datesAsked: map[string]bool{},

		accessible: opt.Accessibility,
		selfUpdate: !opt.NoSelfUpdate,
	}
	m.ask.on, m.ask.model, m.ask.effort = opt.AssistantOn, opt.AssistantModel, opt.AssistantEffort
	if opt.CheckUpdate != nil {
		m.updateChecked = opt.Now() // Init's check
	}
	var wrong []string
	m.custom, wrong = readCustom(opt.Keys)
	m.keys = customKeyMap(m.custom)
	opt.Warnings = append(opt.Warnings, wrong...)
	th, known := themeByID(opt.Theme)
	if !known {
		opt.Warnings = append(opt.Warnings, "no theme named “"+opt.Theme+"”: press "+keyName(m.keys.Settings)+" to choose one")
	}
	m.setTheme(th)
	m.timer.last = m.timerSession()
	m.timer.reading = opt.Session != nil && opt.Session.Reading() // Init goes on with it
	m.timer.loadRev = m.timer.last.Rev
	if len(opt.Warnings) > 0 {
		m.status, m.statusErr = strings.Join(opt.Warnings, " · "), true
	}
	return m
}

// Messages.
type (
	loadedMsg struct {
		gen  int
		snap *store.Snapshot
		err  error
	}
	actionMsg struct {
		id       string
		action   int // its number (see nextAction)
		ok       string
		err      error
		undo     *undoEntry
		selectID string
		// keepUndo is an undo kept even though err is set: the action was
		// partly done.
		keepUndo *undoEntry
		// failed is the tasks of a batch that weren't changed.
		failed []string
		// redo redoes what this undid. history marks an undo or a redo:
		// anything else is a new change, which leaves nothing to redo.
		redo    *redoEntry
		history bool
	}
	previewMsg struct {
		seq int
		res previewState
	}
	updateMsg      struct{ version string }
	previewDueMsg  struct{ seq int }
	clearStatusMsg struct{ seq int }
	refreshTickMsg struct{}
)

// Init starts the first load (New already counted it in loadGen).
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{loadCmd(m.st, m.loadGen, false), m.spin.Tick, m.refreshTick(), tea.RequestBackgroundColor, m.checkUpdate(), m.timerTick()}
	if s := m.opt.Session; s != nil && s.Known() {
		cmds = append(cmds, m.timerSync())
	} else if m.timer.reading {
		cmds = append(cmds, m.readTimerCmd())
	}
	return tea.Batch(cmds...)
}

// checkUpdate asks, in the background, whether a newer otclip is out. A
// check that fails says nothing: it is not what the user came for.
func (m Model) checkUpdate() tea.Cmd {
	check := m.opt.CheckUpdate
	if check == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		v, err := check(ctx)
		if err != nil {
			return nil
		}
		return updateMsg{version: v}
	}
}

// updateRecheck is how long ? waits before it asks again. GitHub answers
// 60 checks an hour from one address.
const updateRecheck = time.Minute

// recheckUpdate asks again, as the ? list does each time it opens, unless
// the last check began less than updateRecheck ago.
func (m *Model) recheckUpdate() tea.Cmd {
	if m.opt.CheckUpdate == nil {
		return nil
	}
	now := m.opt.Now()
	if since := now.Sub(m.updateChecked); since >= 0 && since < updateRecheck {
		return nil
	}
	m.updateChecked = now
	return m.checkUpdate()
}

// askUpdate offers the newer release, once, when nothing else is on the
// screen: a warning, a prompt or the ? list isn't pushed aside for it.
func (m *Model) askUpdate() {
	if !m.offerUpdate || m.mode != modeNormal || m.status != "" || m.showHelp {
		return
	}
	m.offerUpdate, m.updateAsked = false, true
	m.mode = modeConfirmUpdate
	m.ensureVisible()
}

// UpdateTo is the version the user chose to update to when they quit, or
// "" when they didn't.
func (m Model) UpdateTo() string { return m.updateTo }

// updateNotice says a newer release is out and where to get it. withCurrent
// adds the version running, for where the screen doesn't already show it.
func (m Model) updateNotice(withCurrent bool) string {
	if m.newVersion == "" {
		return ""
	}
	s := "otclip " + m.newVersion + " is available"
	if withCurrent && m.opt.Version != "" {
		s += " (this is " + m.opt.Version + ")"
	}
	if m.opt.UpdateURL != "" {
		s += ": " + m.opt.UpdateURL
	}
	return s
}

func (m *Model) load() tea.Cmd {
	m.loading, m.reloadQueued = true, false
	m.loadGen++
	m.covered, m.loadActions = map[string]int{}, m.actions
	if m.inflight > 0 {
		m.loadActions = -1
	}
	for id, p := range m.pending {
		if p.done {
			m.covered[id] = p.action
		}
	}
	m.timer.loadRev = m.timerSession().Rev
	return loadCmd(m.st, m.loadGen, m.viewOn && m.viewID == placeTrash)
}

// loadCmd loads a snapshot, with the Trash when trash is set.
func loadCmd(st *store.Store, gen int, trash bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		snap, err := st.LoadWith(ctx, store.LoadOptions{Trash: trash})
		return loadedMsg{gen: gen, snap: snap, err: err}
	}
}

func (m Model) refreshTick() tea.Cmd {
	if m.opt.RefreshInterval <= 0 {
		return nil
	}
	return tea.Tick(m.opt.RefreshInterval, func(time.Time) tea.Msg { return refreshTickMsg{} })
}

func (m *Model) flash(msg string, isErr bool) tea.Cmd {
	if m.batch != nil { // forEach says it, with the rest
		m.batch.notes = append(m.batch.notes, batchNote{msg, isErr})
		return nil
	}
	m.status, m.statusErr = msg, isErr
	m.statusSeq++
	seq := m.statusSeq
	d := 4 * time.Second
	if isErr {
		d = 10 * time.Second
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return clearStatusMsg{seq: seq} })
}

func (m *Model) today() time.Time { return m.opt.Now() }

// Update handles messages, and then asks when the selected task repeats
// next if the bar needs to know.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if mm, ok := next.(Model); ok {
		if ask := mm.askSelectedRepeat(); ask != nil {
			return mm, tea.Batch(cmd, ask)
		}
		return mm, cmd
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(10, msg.Width-2*padX-16))
		m.notes.SetWidth(max(20, m.innerWidth()-2))
		m.ensureVisible()
		return m, nil

	case tea.BackgroundColorMsg:
		m.lightBg = !msg.IsDark()
		return m, nil

	case tea.KeyboardEnhancementsMsg:
		m.shiftEnter = msg.SupportsKeyDisambiguation()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		m.frame++
		return m, tea.Batch(cmd, m.watchTimer())

	case timerMsg:
		return m.gotTimer(msg)

	case timerReadMsg:
		return m.gotTimerRead(msg)

	case timerEndedMsg:
		m.timer.ending = false
		if msg.err != nil {
			m.timer.failed = msg.err.Error()
		}
		cmd := m.watchTimer()
		if m.timer.open {
			cmd = tea.Batch(cmd, m.timerSync()) // for the time worked
		}
		return m, cmd

	case timerPollMsg:
		return m, m.pollTimer()

	case timerRingMsg:
		return m, m.ring()

	case effectDoneMsg:
		return m, m.reloadChanged()

	case loadedMsg:
		if msg.gen != m.loadGen {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			cmd := m.flash("Couldn't load tasks: "+msg.err.Error(), true)
			if m.reloadQueued || m.savedSince() {
				cmd = tea.Batch(cmd, m.load())
			}
			return m, cmd
		}
		if msg.snap.ViewsErr != nil && m.snap != nil && m.snap.ViewsErr == nil {
			// The views didn't load this time: keep the ones we have.
			msg.snap.Views, msg.snap.Sections, msg.snap.ViewsErr = m.snap.Views, m.snap.Sections, nil
		}
		m.settle(msg.snap)
		m.snap = msg.snap
		m.forgetFailedRepeats()
		if m.loadActions == m.actions { // it has every change
			m.focusOverride, m.hasOverride = nil, false
		}
		m.rebuild()
		var cmd tea.Cmd
		if m.viewGone {
			m.viewGone = false
			cmd = m.flash("That view was deleted", false)
		}
		if msg.snap.DecryptErrors > 0 {
			cmd = m.flash(plural(msg.snap.DecryptErrors, "value")+" could not be decrypted: run `otclip unlock` again if your passphrase changed", true)
		}
		if gone := m.timerTaskGone(); gone != nil {
			cmd = tea.Batch(cmd, gone)
		}
		cmd = tea.Batch(cmd, m.askAhead())
		if m.reloadQueued {
			return m, tea.Batch(cmd, m.load())
		}
		return m, tea.Batch(cmd, m.reloadChanged())

	case actionMsg:
		m.inflight--
		var cmds []tea.Cmd
		if !msg.history && (msg.undo != nil || msg.keepUndo != nil) {
			m.redo = nil
		}
		if msg.redo != nil {
			m.redo = append(m.redo, *msg.redo)
		}
		if msg.err != nil {
			delete(m.pending, msg.id)
			for _, id := range msg.failed {
				delete(m.pending, id)
			}
			cmds = append(cmds, m.flash(msg.err.Error(), true))
			if msg.keepUndo != nil {
				m.undo = append(m.undo, *msg.keepUndo)
			}
		} else {
			if msg.undo != nil {
				m.undo = append(m.undo, *msg.undo)
				if len(m.undo) > 50 {
					m.undo = m.undo[1:]
				}
			}
			if msg.selectID != "" {
				m.wantSel = msg.selectID
			}
			if msg.ok != "" {
				cmds = append(cmds, m.flash(msg.ok, false))
			}
		}
		if m.markSaved(msg.action) {
			cmds = append(cmds, m.reloadChanged())
		} else { // it has no row: an undo, a new task
			cmds = append(cmds, m.reload())
		}
		m.rebuild()
		return m, tea.Batch(cmds...)

	case previewDueMsg:
		if msg.seq != m.previewSeq || !m.parsing() {
			return m, nil
		}
		return m, m.serverPreview(msg.seq, m.input.Value())

	case previewMsg:
		if msg.seq == m.previewSeq && m.parsing() {
			p := msg.res
			m.preview = &p
		}
		return m, nil

	case moveResolvedMsg:
		if msg.err != nil {
			return m, m.flash(msg.err.Error(), true)
		}
		return m, m.moveAll(msg.tasks, msg.when)

	case datesAheadMsg:
		return m, m.gotDatesAhead(msg)

	case promptsMsg:
		return m.gotPrompts(msg)

	case answerMsg:
		return m.gotAnswer(msg)

	case updateMsg:
		if msg.version == m.newVersion {
			return m, nil // nothing new
		}
		// A release newer than the one offered is offered too.
		m.newVersion, m.offerUpdate, m.updateAsked = msg.version, false, false
		if m.newVersion != "" && m.opt.OfferUpdate && m.selfUpdate {
			m.offerUpdate = true
			m.askUpdate()
			return m, nil
		}
		// Say so once, unless something else is being said: the header and
		// the help keep showing it.
		if m.newVersion != "" && m.status == "" && m.mode == modeNormal && !m.showHelp {
			return m, m.flash(m.updateNotice(true), false)
		}
		return m, nil

	case clearStatusMsg:
		if msg.seq == m.statusSeq {
			m.status = ""
			m.askUpdate()
		}
		return m, nil

	case refreshTickMsg:
		var cmd tea.Cmd
		if m.inflight == 0 && (m.mode == modeNormal || m.mode == modeTimer) && !m.loading {
			cmd = m.load()
		}
		return m, tea.Batch(cmd, m.refreshTick())

	case tea.KeyPressMsg:
		m.wantSel = "" // the user has moved on
		m.timer.rings = 0
		if m.mode != modeNormal {
			return m.updateInput(msg)
		}
		return m.updateNormal(msg)
	}

	if m.mode == modeNotes || m.mode == modePrompt { // a paste, or the cursor's blink
		var cmd tea.Cmd
		m.notes, cmd = m.notes.Update(msg)
		m.ensureVisible()
		return m, cmd
	}
	if m.mode != modeNormal {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := m.keys
	// In the Trash, r restores, as in OpenTodo; ctrl+r still refreshes.
	if m.inTrash() && key.Matches(msg, k.Restore) {
		ts := m.acting()
		if len(ts) == 1 {
			if _, busy := m.pending[ts[0].ID]; busy {
				return m, m.flash("Still saving “"+ts[0].Title+"”…", false)
			}
		}
		ts = topmost(ts, func(t api.Task) []api.Task { return trashedWith(m.snap.Trash, t) })
		return m, m.forEach(ts, "Restored %s", "restore", m.restore)
	}
	switch {
	case key.Matches(msg, k.Quit):
		m.mode = modeConfirmQuit
		m.ensureVisible()
		return m, nil
	case key.Matches(msg, k.Help):
		m.showHelp = !m.showHelp
		m.ensureVisible()
		if m.showHelp {
			return m, m.recheckUpdate()
		}
		m.askUpdate() // what it found waits for the list to close
		return m, nil
	case msg.String() == "esc":
		if len(m.marks.on) > 0 && !m.details && !m.showHelp {
			m.clearMarks()
			m.ensureVisible()
			return m, nil
		}
		if len(m.sub) > 0 && !m.details && !m.showHelp {
			m.closeSubtasks(-1)
			return m, nil
		}
		if m.searchOn && !m.details && !m.showHelp {
			m.closeSearch(true)
			return m, nil
		}
		if m.viewOn && !m.details && !m.showHelp {
			m.closeView()
			return m, nil
		}
		m.details, m.showHelp = false, false
		m.ensureVisible()
		m.askUpdate()
		return m, nil
	case key.Matches(msg, k.Search):
		m.closeSubtasks(-1)
		m.closeView()
		return m, m.openSearch()
	case key.Matches(msg, k.Settings):
		return m, m.openSettings()
	case key.Matches(msg, k.Ask):
		return m, m.openAsk()
	case key.Matches(msg, k.Back):
		m.closeSubtasks(1)
		return m, nil
	case key.Matches(msg, k.Down):
		m.moveCursor(1)
	case key.Matches(msg, k.Up):
		m.moveCursor(-1)
	case key.Matches(msg, k.Go):
		m.mode = modeGo
		m.ensureVisible()
		return m, nil
	case key.Matches(msg, k.Top):
		m.goTop()
	case key.Matches(msg, k.Bottom):
		m.cursor = len(m.lines)
		m.moveCursor(-1)
	case key.Matches(msg, k.PageDown):
		m.moveCursor(max(1, m.listHeight()/2))
	case key.Matches(msg, k.PageUp):
		m.moveCursor(-max(1, m.listHeight()/2))
	case key.Matches(msg, k.NextView):
		m.sub = nil
		if m.searchOn {
			m.closeSearch(false)
		}
		m.closeView()
		m.switchView(1)
	case key.Matches(msg, k.PrevView):
		m.sub = nil
		if m.searchOn {
			m.closeSearch(false)
		}
		m.closeView()
		m.switchView(-1)
	case key.Matches(msg, k.Details):
		m.details = !m.details
		m.ensureVisible()
	case key.Matches(msg, k.Compact):
		m.compact = !m.compact
		m.ensureVisible()
	case key.Matches(msg, k.Refresh):
		return m, m.load()
	case key.Matches(msg, k.New) && len(m.sub) > 0:
		return m, m.flash(keyName(k.AddHere)+" adds a subtask here; "+keyName(k.Back)+" goes back to add a task", false)
	case key.Matches(msg, k.AddSubtask) && len(m.sub) > 0:
		// In the subtask view, a adds to the task shown.
		p, ok := m.subParent()
		if !ok {
			return m, nil
		}
		m.target = p
		return m, m.startInput(modeAddSubtask, "", "Book a hotel fri p2")
	case key.Matches(msg, k.New):
		example := "Call mom tomorrow 4pm p1 #Family every week"
		if m.placeDefaults().project != "" { // the task has a project already
			example = "Call mom tomorrow 4pm p1 every week"
		}
		return m, m.startInput(modeAdd, "", example)
	case key.Matches(msg, k.Undo):
		return m, m.runUndo()
	case key.Matches(msg, k.Redo):
		return m, m.runRedo()
	case key.Matches(msg, k.Mark):
		m.toggleMark()
		m.ensureVisible() // the bar can grow
		return m, nil
	case key.Matches(msg, k.MarkDown):
		m.extendMarks(1)
		m.ensureVisible()
		return m, nil
	case key.Matches(msg, k.MarkUp):
		m.extendMarks(-1)
		m.ensureVisible()
		return m, nil
	case key.Matches(msg, k.MarkAll):
		m.markAll()
		m.ensureVisible()
		return m, nil
	}

	// → opens the selected task, marked or not.
	if t, ok := m.selected(); ok && key.Matches(msg, k.Subtasks) && t.DeletedAt == nil {
		if _, busy := m.pending[t.ID]; !busy {
			return m, m.openSubtasks(t)
		}
	}
	return m.updateTasks(msg)
}

// updateTasks handles the keys that act on the marked tasks, or on the
// selected one when none is marked.
func (m Model) updateTasks(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := m.keys
	ts := m.acting()
	if len(ts) == 0 {
		return m, nil
	}
	t, several := ts[0], len(ts) > 1
	if _, busy := m.pending[t.ID]; busy && !several {
		return m, m.flash("Still saving “"+t.Title+"”…", false)
	}
	if t.DeletedAt != nil && key.Matches(msg, k.Timer, k.Subtasks, k.Complete, k.Tomorrow, k.Today, k.Skip, k.StopRepeat, k.ReopenSubtasks, k.MoveTo, k.Edit, k.Notes,
		k.Estimate, k.Deadline, k.Focus, k.Evening, k.Someday, k.Duplicate, k.AddSubtask, k.Project, k.Labels, k.Energy, k.Priority, k.SetPriority, k.Delete) {
		if several {
			return m, m.flash("These are in the Trash: r restores them", false)
		}
		return m, m.flash(quote(t)+" is in the Trash: r restores it", false)
	}
	if several && key.Matches(msg, k.Timer, k.Edit, k.Notes, k.AddSubtask, k.Duplicate) {
		return m, m.flash("That key works on one task at a time: esc takes the marks off", false)
	}
	// What is done can be reopened, but not planned.
	open := slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return t.CompletedAt != nil })
	if key.Matches(msg, k.Tomorrow, k.Today, k.MoveTo, k.Skip, k.StopRepeat, k.ReopenSubtasks, k.Focus, k.Someday, k.Timer) {
		if len(open) == 0 {
			if several {
				return m, m.flash("These are done; "+keyName(k.Complete)+" reopens them", false)
			}
			return m, m.flash(quote(t)+" is done; "+keyName(k.Complete)+" reopens it", false)
		}
		ts = open
	}
	all := func(is func(t api.Task) bool) bool {
		return !slices.ContainsFunc(ts, func(t api.Task) bool { return !is(t) })
	}
	switch {
	case key.Matches(msg, k.Complete) && len(open) == 0:
		return m, m.forEach(ts, "Reopened %s", "reopen", m.reopen)
	case key.Matches(msg, k.Complete):
		return m, m.completeByKey(open)
	case key.Matches(msg, k.Project) && len(m.sub) > 0:
		return m, m.flash("Subtasks stay in their parent’s project; "+keyName(k.Back)+" goes back to move it", false)
	case key.Matches(msg, k.Tomorrow):
		return m, m.moveByKey(ts, m.today().AddDate(0, 0, 1).Format(time.DateOnly))
	case key.Matches(msg, k.Today):
		return m, m.moveByKey(ts, m.today().Format(time.DateOnly))
	case key.Matches(msg, k.Skip):
		return m, m.skipByKey(ts)
	case key.Matches(msg, k.StopRepeat):
		return m, m.forEach(ts, "Stopped the repeat of %s", "repeat of", m.stopRepeat)
	case key.Matches(msg, k.ReopenSubtasks):
		// For several: on, unless it is on for all that can have it.
		can := slices.DeleteFunc(slices.Clone(ts), func(t api.Task) bool { return !canReopenSubtasks(t) || m.progress[t.ID].Total == 0 })
		if len(can) == 0 {
			can = ts // to say why not
		}
		on, done := false, "Subtasks of %s stay done when they repeat"
		if slices.ContainsFunc(can, func(t api.Task) bool { return !t.ReopenSubtasks }) {
			on, done = true, "Subtasks of %s reopen each time they repeat"
		}
		return m, m.forEach(can, done, "subtasks setting of", func(t api.Task) tea.Cmd { return m.setReopenSubtasks(t, on) })
	case key.Matches(msg, k.MoveTo):
		m.setTargets(ts)
		return m, m.startInput(modeMove, "", "tomorrow, fri 3pm, +3, 12-24 noon, next week…")
	case key.Matches(msg, k.Edit):
		m.setTargets(ts)
		return m, m.startInput(modeEdit, t.Title, "")
	case key.Matches(msg, k.Notes):
		return m, m.openNotes(t)
	case key.Matches(msg, k.Estimate):
		m.setTargets(ts)
		current := ""
		if !several && t.Estimate != nil && *t.Estimate > 0 {
			current = formatMinutes(*t.Estimate)
		}
		return m, m.startInput(modeEstimate, current, "30m, 1h30, 2h, 1.5h… or none")
	case key.Matches(msg, k.Deadline):
		m.setTargets(ts)
		return m, m.startInput(modeDeadline, "", "fri, tomorrow, +3, 12-24, 2026-12-24… or none")
	case key.Matches(msg, k.Focus):
		return m, m.toggleFocus(ts)
	case key.Matches(msg, k.Timer):
		return m, m.startTimer(t)
	case key.Matches(msg, k.Evening):
		// Several go in, unless they are all in it already.
		on, done := true, "Put %s in This Evening"
		if all(func(t api.Task) bool { return t.Evening }) {
			on, done = false, "Took %s out of This Evening"
		}
		return m, m.forEach(ts, done, "This Evening for", func(t api.Task) tea.Cmd { return m.setEvening(t, on) })
	case key.Matches(msg, k.Someday):
		park, done := true, "Parked %s in Someday"
		if all(isSomeday) {
			park, done = false, "Brought %s back from Someday"
		}
		return m, m.forEach(ts, done, "someday", func(t api.Task) tea.Cmd { return m.setSomeday(t, park) })
	case key.Matches(msg, k.Duplicate):
		return m, m.duplicate(t)
	case key.Matches(msg, k.AddSubtask):
		m.setTargets(ts)
		return m, m.startInput(modeAddSubtask, "", "Book a hotel fri p2")
	case key.Matches(msg, k.Project):
		m.setTargets(topmost(ts, func(t api.Task) []api.Task { return m.snap.Descendants(t.ID) }))
		m.picks, m.pickSel = m.projectPicks(), 0
		return m, m.startInput(modePickProject, "", "type to filter")
	case key.Matches(msg, k.Labels):
		m.setTargets(ts)
		m.picks, m.pickSel = m.labelPicks(ts), 0
		return m, m.startInput(modePickLabel, "", "type to filter")
	case key.Matches(msg, k.Energy):
		return m, m.openEnergy(ts)
	case key.Matches(msg, k.Priority):
		return m, m.setPriorityAll(ts, int(msg.String()[0]-'0'))
	case key.Matches(msg, k.SetPriority):
		m.setTargets(ts)
		m.mode = modePriority
		m.ensureVisible()
		return m, nil
	case key.Matches(msg, k.Delete):
		m.setTargets(topmost(ts, func(t api.Task) []api.Task { return m.snap.Descendants(t.ID) }))
		m.mode = modeConfirmDelete
		return m, nil
	}
	return m, nil
}

// adding reports whether a new task or subtask is being typed.
func (m Model) adding() bool { return m.mode == modeAdd || m.mode == modeAddSubtask }

// parsing reports whether the line typed is read as quick-add: a new task,
// or an edited one.
func (m Model) parsing() bool { return m.adding() || m.mode == modeEdit }

func (m *Model) startInput(md mode, value, placeholder string) tea.Cmd {
	m.mode = md
	m.preview = nil
	m.sugSel, m.sugHidden = 0, sugToken{}
	m.input.Reset()
	m.input.Placeholder = placeholder
	m.input.SetValue(value)
	m.input.CursorEnd()
	m.ensureVisible()
	return m.input.Focus()
}

func (m *Model) endInput() {
	m.mode = modeNormal
	if m.timer.open {
		m.mode = modeTimer
	}
	m.preview = nil
	m.previewSeq++
	m.input.Blur()
	m.notes.Blur()
	m.ensureVisible()
}

func (m Model) updateInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeTimer:
		return m.updateTimer(msg)
	case modeTimerLength:
		return m.updateTimerLength(msg)
	case modeTimerSettings:
		return m.updateTimerSettings(msg)
	case modeTimerValue:
		return m.updateTimerValue(msg)
	}
	if m.mode == modeGo {
		return m.updateGo(msg)
	}
	if m.mode == modePriority {
		return m.updatePriority(msg)
	}
	if m.mode == modeConfirmQuit {
		m.endInput()
		// Q Q quits too, for who means it.
		if s := msg.String(); s == "Y" || slices.Contains(m.keys.quitYes(), s) {
			return m, tea.Quit
		}
		return m, nil
	}
	if m.mode == modeConfirmUpdate {
		m.endInput()
		if s := msg.String(); s == "y" || s == "Y" {
			m.updateTo = m.newVersion
			return m, tea.Quit
		}
		return m, m.flash("Not now: `otclip update` installs it whenever you like", false)
	}
	if m.mode == modeConfirmTooFar {
		ts, completing, canceled := m.targets, m.farCompleting, m.tooFarCanceled()
		m.endInput()
		if s := msg.String(); s == "y" || s == "Y" {
			return m, m.completeOrSkip(ts, completing)
		}
		return m, m.flash(canceled, false)
	}
	if m.mode >= modeAskConsent && m.mode <= modePlan {
		return m.updateAsk(msg)
	}
	if m.mode == modeConfirmDelete {
		ts := m.targets
		m.endInput()
		if s := msg.String(); s == "y" || s == "Y" {
			return m, m.forEach(ts, "Moved %s to the Trash", "delete", m.deleteTask)
		}
		return m, m.flash("Delete canceled", false)
	}
	if m.mode == modePickProject {
		if model, cmd, handled := m.updatePicker(msg); handled {
			return model, cmd
		}
	}
	if m.mode == modePickLabel {
		if model, cmd, handled := m.updateLabelPicker(msg); handled {
			return model, cmd
		}
	}
	if m.mode == modePickView {
		if model, cmd, handled := m.updateViewPicker(msg); handled {
			return model, cmd
		}
	}
	if m.mode == modeSettings {
		return m.updateSettings(msg)
	}
	if m.mode == modePickModel || m.mode == modePickEffort {
		return m.updateAskPicker(msg)
	}
	if m.mode == modePickTheme {
		return m.updateThemePicker(msg)
	}
	if m.mode == modeShortcuts {
		return m.updateShortcuts(msg)
	}
	if m.mode == modeShortcutKey {
		return m.updateShortcutKey(msg)
	}
	if m.mode == modeSearch {
		return m.updateSearch(msg)
	}
	if m.mode == modeNotes {
		return m.updateNotes(msg)
	}
	if m.mode == modePickEnergy {
		return m.updateEnergy(msg)
	}
	if m.mode == modeConfirmParent {
		parent := m.target
		m.endInput()
		if s := msg.String(); s == "enter" || s == "y" || s == "Y" {
			if p, ok := m.byID[parent.ID]; ok && p.CompletedAt == nil && p.DeletedAt == nil {
				// Showing its subtasks: go back to the list it leaves.
				if sp, ok := m.subParent(); ok && sp.ID == p.ID {
					m.closeSubtasks(1)
				}
				return m, m.complete(p)
			}
		}
		return m, nil
	}
	if m.parsing() {
		if model, cmd, handled := m.updateSuggestions(msg); handled {
			return model, cmd
		}
	}
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		return m, nil
	case "enter":
		value := strings.TrimSpace(m.input.Value())
		md, t, ts, pv := m.mode, m.target, m.targets, m.preview
		m.endInput()
		if value == "" {
			return m, nil
		}
		switch md {
		case modeAdd:
			return m, m.create(value, pv, nil)
		case modeAddSubtask:
			return m, m.create(value, pv, &t)
		case modeMove:
			return m, m.moveToExpr(ts, value)
		case modeEdit:
			if value == t.Title {
				return m, nil
			}
			return m, m.editTask(t, value, pv)
		case modeEstimate:
			return m, m.setEstimateExpr(ts, value)
		case modeDeadline:
			return m, m.setDeadlineExpr(ts, value)
		}
		return m, nil
	}
	before, at := m.input.Value(), m.input.Position()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before || m.input.Position() != at {
		m.sugSel = 0
	}
	if m.parsing() && m.input.Value() != before {
		return m, tea.Batch(cmd, m.schedulePreview())
	}
	if (m.mode == modePickProject || m.mode == modePickLabel || m.mode == modePickView) && m.input.Value() != before {
		m.pickSel = 0
		m.ensureVisible()
	}
	return m, cmd
}

// schedulePreview refreshes the quick-add preview: at once with the local
// parser, after a short pause with the server's (it allows 60 a minute).
func (m *Model) schedulePreview() tea.Cmd {
	m.previewSeq++
	line := strings.TrimSpace(m.input.Value())
	if line == "" {
		m.preview = nil
		return nil
	}
	if !m.opt.ServerQuickAdd {
		p := m.localPreview(line)
		if m.mode == modeEdit {
			p = parseEditLocal(m.snap, m.target, line, m.today())
		}
		m.preview = &p
		return nil
	}
	seq := m.previewSeq
	return tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg { return previewDueMsg{seq: seq} })
}

func (m *Model) moveCursor(delta int) {
	if len(m.lines) == 0 {
		return
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	moved, i := 0, m.cursor
	last := -1
	for n := 0; n < abs(delta); n++ {
		j := i + step
		for j >= 0 && j < len(m.lines) && m.lines[j].kind != lineTask {
			j += step
		}
		if j < 0 || j >= len(m.lines) {
			break
		}
		i, last = j, j
		moved++
	}
	if last >= 0 {
		m.cursor = last
		m.selID = m.lines[last].task.ID
	} else if m.cursor < 0 || m.cursor >= len(m.lines) || m.lines[m.cursor].kind != lineTask {
		m.cursor = m.firstTask()
	}
	m.ensureVisible()
}

func (m *Model) firstTask() int {
	for i, l := range m.lines {
		if l.kind == lineTask {
			return i
		}
	}
	return 0
}

// goTop selects the first task.
func (m *Model) goTop() {
	m.cursor = -1
	m.moveCursor(1)
}

// updateGo handles the key after g: a list to go to, or g again for the top.
// Any other key does nothing, rather than what it does on its own: OpenTodo
// has more places to go, and g c there must not complete a task here.
func (m Model) updateGo(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.endInput()
	if m.timer.open && key.Matches(msg, append(m.keys.goPlaces(), m.keys.Go)...) {
		m.closeTimer() // to where it goes
	}
	switch k := m.keys; {
	case msg.String() == "esc" || msg.String() == "ctrl+c":
	case key.Matches(msg, k.GoTimer) && m.opt.Session != nil:
		return m, m.openTimer("")
	case key.Matches(msg, k.Go):
		m.goTop()
	case key.Matches(msg, k.GoInbox):
		m.goToView(viewInbox)
	case key.Matches(msg, k.GoToday):
		m.goToView(viewToday)
	case key.Matches(msg, k.GoUpcoming):
		m.goToView(viewUpcoming)
	case key.Matches(msg, k.GoAnytime):
		return m, m.openPlace(placeAnytime)
	case key.Matches(msg, k.GoSomeday):
		return m, m.openPlace(placeSomeday)
	case key.Matches(msg, k.GoCompleted):
		return m, m.openPlace(placeCompleted)
	case key.Matches(msg, k.GoTrash):
		return m, m.openPlace(placeTrash)
	case key.Matches(msg, k.GoLabels):
		return m, m.openPlacePicker(pickLabels)
	case key.Matches(msg, k.GoProjects):
		return m, m.openPlacePicker(pickProjects)
	case key.Matches(msg, k.GoViews):
		return m, m.openViewPicker()
	case key.Matches(msg, k.GoBuiltIn):
		return m, m.openBuiltInPicker()
	case key.Matches(msg, k.GoSettings):
		return m, m.openSettings()
	default:
		return m, m.flash("g "+msg.String()+" goes nowhere here; "+keyName(m.keys.Help)+" lists where g goes", true)
	}
	return m, nil
}

// updatePriority handles the key after p: 1 to 4. As after g, any other key
// does nothing, rather than what it does on its own.
func (m Model) updatePriority(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ts := m.targets
	m.endInput()
	switch k := m.keys; {
	case msg.String() == "esc" || msg.String() == "ctrl+c":
	case key.Matches(msg, k.Priority):
		return m, m.setPriorityAll(ts, int(msg.String()[0]-'0'))
	default:
		return m, m.flash("p "+msg.String()+" isn't a priority: press p, then 1 to 4", true)
	}
	return m, nil
}

// goToView leaves whatever is open and shows the list v.
func (m *Model) goToView(v viewKind) {
	m.sub = nil
	if m.searchOn {
		m.closeSearch(false)
	}
	m.closeView()
	m.switchView(int(v) - int(m.view))
}

func (m *Model) switchView(delta int) {
	m.view = (m.view + viewKind(delta) + numViews) % numViews
	m.selID = ""
	m.top, m.cursor = 0, 0
	m.rebuild()
}

func (m Model) selected() (api.Task, bool) {
	if m.cursor < 0 || m.cursor >= len(m.lines) || m.lines[m.cursor].kind != lineTask {
		return api.Task{}, false
	}
	return m.lines[m.cursor].task, true
}

// rebuild recomputes the visible lines from the snapshot and keeps the
// selection on the same task when it is still listed.
func (m *Model) rebuild() {
	if m.snap == nil {
		return
	}
	now := m.today()
	m.byID = make(map[string]api.Task, len(m.snap.Tasks))
	for _, t := range m.snap.Tasks {
		m.byID[t.ID] = t
	}
	m.progress = agenda.ProgressOf(m.snap.Tasks)
	// Kept subtasks (open under a completed task) are listed nowhere, as in
	// OpenTodo; they still count in their parent's progress.
	tasks := agenda.WithoutKept(m.snap.Tasks)
	focusFrom := &store.Snapshot{Tasks: tasks, FocusDate: m.snap.FocusDate, Focus: m.snap.Focus}
	if m.hasOverride {
		focusFrom.FocusDate, focusFrom.Focus = now.Format(time.DateOnly), m.focusOverride
	}
	m.focus = focusFrom.FocusIDs(now.Format(time.DateOnly))
	m.focusSet = make(map[string]bool, len(m.focus))
	for _, id := range m.focus {
		m.focusSet[id] = true
	}
	inboxGroups := agenda.InboxGroups(tasks, m.snap.Sections)
	todayGroups := agenda.Today(tasks, now, m.focus)
	upcomingGroups := agenda.Upcoming(tasks, now, m.opt.UpcomingDays, m.focus)
	// The Inbox counts what is left to sort, subtasks included.
	m.counts[viewInbox] = countTasks(inboxGroups)
	m.counts[viewToday] = countTasks(todayGroups)
	// Upcoming's count is its own days' tasks, focus or not, not today's focus.
	m.counts[viewUpcoming] = countTasks(agenda.Upcoming(tasks, now, m.opt.UpcomingDays, nil))
	groups := todayGroups
	switch m.view {
	case viewInbox:
		groups = inboxGroups
	case viewUpcoming:
		groups = upcomingGroups
	}
	if m.searchOn {
		groups = []agenda.Group{agenda.Search(tasks, m.snap.Projects, m.snap.Labels, now, m.query)}
	}
	// A saved view: its groups, and what there is to say about its query.
	var notes []string
	if v, ok := m.currentView(); ok {
		res := m.evalView(v, tasks, m.filterEnv())
		groups, notes, m.viewCount = res.groups, res.notes, res.open
		switch {
		case res.broken:
			m.viewCount = -1
		case len(groups) == 0 && res.empty != "":
			notes = append(notes, res.empty)
		case len(groups) == 0:
			notes = append(notes, "No task matches this view")
		}
	} else if m.viewOn {
		// The view was deleted, on another device: back to the list.
		m.viewOn, m.viewID, m.viewGone = false, "", true
		m.selID = m.viewPrev
	}
	if sg, ok := m.subtaskGroups(); ok {
		groups, notes = sg, nil
	}

	prevIdx := m.cursor
	m.lines = m.lines[:0]
	for _, n := range notes {
		m.lines = append(m.lines, line{kind: lineNote, text: n})
	}
	for gi, g := range groups {
		if gi > 0 || len(notes) > 0 {
			m.lines = append(m.lines, line{kind: lineBlank})
		}
		m.lines = append(m.lines, line{kind: lineHeader, text: g.Title, group: g.Key, count: len(g.Tasks)})
		switch {
		case len(g.Tasks) > 0:
		case g.Key == groupSubOpen:
			m.lines = append(m.lines, line{kind: lineNote, text: "No open subtasks — press " + keyName(m.keys.AddHere) + " to add one"})
		case g.Key == agenda.InboxKey:
			m.lines = append(m.lines, line{kind: lineNote, text: "Nothing to sort — press " + keyName(m.keys.New) + " to add a task"})
		case g.Key != agenda.SearchKey:
			m.lines = append(m.lines, line{kind: lineNote, text: "Nothing due — press " + keyName(m.keys.New) + " to add a task"})
		case strings.TrimSpace(m.query) == "":
			m.lines = append(m.lines, line{kind: lineNote, text: "Type part of a task's name"})
		default:
			m.lines = append(m.lines, line{kind: lineNote, text: "No open task matches"})
		}
		// A subtask listed in the same group as its parent goes under it,
		// except in a saved view that lists its tasks flat.
		nested, depth := g.Tasks, make([]int, len(g.Tasks))
		if !g.Flat {
			nested, depth = agenda.Nest(g.Tasks)
		}
		for i, t := range nested {
			m.lines = append(m.lines, line{kind: lineTask, group: g.Key, task: t, depth: depth[i]})
		}
	}
	if len(groups) == 0 && len(notes) == 0 {
		m.lines = append(m.lines, line{kind: lineNote, text: "Nothing in the next " + plural(m.opt.UpcomingDays, "day") + "."})
	}

	m.keepMarks()
	m.cursor = -1
	for i, l := range m.lines {
		if m.wantSel != "" && l.kind == lineTask && l.task.ID == m.wantSel {
			m.selID, m.wantSel = m.wantSel, ""
			m.cursor = i
			break
		}
	}
	if m.cursor < 0 && m.selID != "" {
		// A view grouped by label lists a task under each of its labels:
		// stay on the line the selection was on when it still holds the task.
		if prevIdx >= 0 && prevIdx < len(m.lines) && m.lines[prevIdx].kind == lineTask && m.lines[prevIdx].task.ID == m.selID {
			m.cursor = prevIdx
		}
		for i, l := range m.lines {
			if m.cursor >= 0 {
				break
			}
			if l.kind == lineTask && l.task.ID == m.selID {
				m.cursor = i
			}
		}
	}
	if m.cursor < 0 {
		// The selected task left the view: stay at the same position.
		m.cursor = min(max(prevIdx, 0), len(m.lines)-1)
		if m.cursor >= 0 && m.lines[m.cursor].kind != lineTask {
			m.moveCursor(1)
			if m.lines[m.cursor].kind != lineTask {
				m.moveCursor(-1)
			}
		}
		if t, ok := m.selected(); ok {
			m.selID = t.ID
		}
	}
	m.ensureVisible()
}

// stepOff moves the selection off the tasks in leaving, which are about to
// leave the view: to the next task that stays, else the previous one. It
// skips completed tasks too (the subtask view and some saved views list
// them), so that c c completes open tasks one after another instead of
// reopening a finished one.
func (m *Model) stepOff(leaving map[string]bool) {
	if t, ok := m.selected(); !ok || !leaving[t.ID] {
		return
	}
	leaving = m.withFollowers(leaving)
	start, startID := m.cursor, m.selID
	for _, dir := range []int{1, -1} {
		m.cursor = start
		for {
			prev := m.cursor
			m.moveCursor(dir)
			if m.cursor == prev {
				break
			}
			l := m.lines[m.cursor]
			if !leaving[l.task.ID] && l.task.CompletedAt == nil {
				return
			}
		}
	}
	// Nowhere to go: stay put.
	m.cursor, m.selID = start, startID
	m.ensureVisible()
}

// withFollowers adds to leaving the subtasks that go along: in a list by day,
// those with no date of their own are under their parent, whatever its day.
func (m *Model) withFollowers(leaving map[string]bool) map[string]bool {
	out := maps.Clone(leaving)
	var parents []api.Task // the tasks the line is nested under
	for _, l := range m.lines {
		if l.kind != lineTask || !agenda.IsByDay(l.group) {
			continue
		}
		parents = append(parents[:min(l.depth, len(parents))], l.task)
		if n := len(parents); n > 1 && out[parents[n-2].ID] && agenda.GoesWithParent(l.task, m.today()) {
			out[l.task.ID] = true
		}
	}
	return out
}

func countTasks(gs []agenda.Group) int {
	n := 0
	for _, g := range gs {
		n += len(g.Tasks)
	}
	return n
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
