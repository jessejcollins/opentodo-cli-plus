package tui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Custom shortcuts: the [keys] table of the config file gives a shortcut
// other keys, and the settings have a screen that writes it. A shortcut that
// isn't in the table keeps its own keys, except those given to another one.

// shortcut is a key binding whose keys can be changed.
type shortcut struct {
	id      string // its name in the config file
	name    string // what the settings call it
	binding func(k *keyMap) *key.Binding
}

// shortcuts are those that can be changed, in the order the settings list
// them. The keys that can't be (see fixedKeys) aren't here.
var shortcuts = []shortcut{
	{"complete", "complete", func(k *keyMap) *key.Binding { return &k.Complete }},
	{"tomorrow", "move to tomorrow", func(k *keyMap) *key.Binding { return &k.Tomorrow }},
	{"today", "move to today", func(k *keyMap) *key.Binding { return &k.Today }},
	{"skip", "skip an occurrence", func(k *keyMap) *key.Binding { return &k.Skip }},
	{"stop_repeat", "stop repeating", func(k *keyMap) *key.Binding { return &k.StopRepeat }},
	{"reopen_subtasks", "reopen subtasks", func(k *keyMap) *key.Binding { return &k.ReopenSubtasks }},
	{"focus", "today's focus", func(k *keyMap) *key.Binding { return &k.Focus }},
	{"evening", "this evening", func(k *keyMap) *key.Binding { return &k.Evening }},
	{"someday", "someday", func(k *keyMap) *key.Binding { return &k.Someday }},
	{"schedule", "schedule", func(k *keyMap) *key.Binding { return &k.MoveTo }},
	{"project", "move to a project", func(k *keyMap) *key.Binding { return &k.Project }},
	{"labels", "labels", func(k *keyMap) *key.Binding { return &k.Labels }},
	{"new", "new task", func(k *keyMap) *key.Binding { return &k.New }},
	{"add_subtask", "add a subtask", func(k *keyMap) *key.Binding { return &k.AddSubtask }},
	{"edit", "edit", func(k *keyMap) *key.Binding { return &k.Edit }},
	{"notes", "notes", func(k *keyMap) *key.Binding { return &k.Notes }},
	{"estimate", "estimate", func(k *keyMap) *key.Binding { return &k.Estimate }},
	{"deadline", "deadline", func(k *keyMap) *key.Binding { return &k.Deadline }},
	{"energy", "energy", func(k *keyMap) *key.Binding { return &k.Energy }},
	{"duplicate", "duplicate", func(k *keyMap) *key.Binding { return &k.Duplicate }},
	{"delete", "delete", func(k *keyMap) *key.Binding { return &k.Delete }},
	{"undo", "undo", func(k *keyMap) *key.Binding { return &k.Undo }},
	{"redo", "redo", func(k *keyMap) *key.Binding { return &k.Redo }},
	{"down", "down", func(k *keyMap) *key.Binding { return &k.Down }},
	{"up", "up", func(k *keyMap) *key.Binding { return &k.Up }},
	{"top", "top of the list", func(k *keyMap) *key.Binding { return &k.Top }},
	{"bottom", "bottom of the list", func(k *keyMap) *key.Binding { return &k.Bottom }},
	{"page_down", "page down", func(k *keyMap) *key.Binding { return &k.PageDown }},
	{"page_up", "page up", func(k *keyMap) *key.Binding { return &k.PageUp }},
	{"subtasks", "open the subtasks", func(k *keyMap) *key.Binding { return &k.Subtasks }},
	{"back", "back from the subtasks", func(k *keyMap) *key.Binding { return &k.Back }},
	{"mark", "mark", func(k *keyMap) *key.Binding { return &k.Mark }},
	{"mark_down", "mark a range, down", func(k *keyMap) *key.Binding { return &k.MarkDown }},
	{"mark_up", "mark a range, up", func(k *keyMap) *key.Binding { return &k.MarkUp }},
	{"mark_all", "mark all", func(k *keyMap) *key.Binding { return &k.MarkAll }},
	{"next_list", "next list", func(k *keyMap) *key.Binding { return &k.NextView }},
	{"previous_list", "previous list", func(k *keyMap) *key.Binding { return &k.PrevView }},
	{"search", "search", func(k *keyMap) *key.Binding { return &k.Search }},
	{"focus_timer", "focus timer", func(k *keyMap) *key.Binding { return &k.Timer }},
	{"ask", "ask Claude", func(k *keyMap) *key.Binding { return &k.Ask }},
	{"details", "details", func(k *keyMap) *key.Binding { return &k.Details }},
	{"compact", "compact view", func(k *keyMap) *key.Binding { return &k.Compact }},
	{"refresh", "refresh", func(k *keyMap) *key.Binding { return &k.Refresh }},
	{"settings", "settings", func(k *keyMap) *key.Binding { return &k.Settings }},
	{"help", "all keys", func(k *keyMap) *key.Binding { return &k.Help }},
	{"quit", "quit", func(k *keyMap) *key.Binding { return &k.Quit }},
}

// quitID is the one shortcut that always has a key: the way out can't get
// lost.
const quitID = "quit"

// fixedKeys are the keys no shortcut can have, and what each does.
var fixedKeys = map[string]string{
	"esc": "goes back",
	"g":   "goes to a list",
	"p":   "sets a priority",
	"1":   "sets a priority", "2": "sets a priority", "3": "sets a priority", "4": "sets a priority",
}

func shortcutByID(id string) (shortcut, bool) {
	i := slices.IndexFunc(shortcuts, func(s shortcut) bool { return s.id == id })
	if i < 0 {
		return shortcut{}, false
	}
	return shortcuts[i], true
}

// ownKeys are the keys s has unless the config says otherwise.
func (s shortcut) ownKeys() []string {
	k := newKeyMap()
	return s.keysIn(&k)
}

// keysIn are the keys s has in k.
func (s shortcut) keysIn(k *keyMap) []string { return slices.Clone(s.binding(k).Keys()) }

// Other ways to write a key, and the modifiers in the order a key press
// names them.
var (
	keyAliases = map[string]string{"del": "delete", "bksp": "backspace", "pgdn": "pgdown", "pagedown": "pgdown", "pageup": "pgup",
		"escape": "esc", "return": "enter", "ins": "insert", "↑": "up", "↓": "down", "←": "left", "→": "right", " ": "space"}
	modAliases = map[string]string{"control": "ctrl", "option": "alt", "opt": "alt", "cmd": "super", "command": "super", "win": "super"}
	modOrder   = []string{"ctrl", "alt", "shift", "meta", "hyper", "super"}
	namedKeys  = map[string]bool{"enter": true, "tab": true, "backspace": true, "esc": true, "space": true, "up": true, "down": true,
		"left": true, "right": true, "begin": true, "insert": true, "delete": true, "pgup": true, "pgdown": true, "home": true, "end": true}
)

func init() {
	for i := 1; i <= 24; i++ {
		namedKeys[fmt.Sprintf("f%d", i)] = true
	}
}

// parseKey reads a key as someone may write it ("F5", "Ctrl+E", "pgdn") and
// returns it as a key press names it.
func parseKey(s string) (string, error) {
	if s != " " {
		s = strings.TrimSpace(s)
	}
	mods, rest := map[string]bool{}, s
	for {
		m, after, ok := strings.Cut(rest, "+")
		if !ok || m == "" || after == "" { // "+" and "ctrl++" end in the + key
			break
		}
		m = strings.ToLower(m)
		if a, ok := modAliases[m]; ok {
			m = a
		}
		if !slices.Contains(modOrder, m) {
			return "", fmt.Errorf("“%s” isn't a key otclip knows", s)
		}
		mods[m], rest = true, after
	}
	name := strings.ToLower(rest)
	if a, ok := keyAliases[name]; ok {
		name = a
	}
	switch r, n := utf8.DecodeRuneInString(rest); {
	case namedKeys[name]:
	case n == 0 || n != len(rest) || !unicode.IsPrint(r):
		return "", fmt.Errorf("“%s” isn't a key otclip knows", s)
	case len(mods) == 0:
		return rest, nil // a character, capital or not
	case len(mods) == 1 && mods["shift"]:
		if up := strings.ToUpper(rest); unicode.IsLetter(r) {
			return up, nil
		}
		return "", fmt.Errorf("instead of “%s”, use the character it types", s)
	}
	out := ""
	for _, m := range modOrder {
		if mods[m] {
			out += m + "+"
		}
	}
	return out + name, nil
}

// readCustom checks the shortcuts of the config file and returns those that
// work, with what is wrong with the others. Quit comes first: no other
// shortcut gets the keys it has.
func readCustom(keys map[string][]string) (map[string][]string, []string) {
	custom, wrong := map[string][]string{}, []string(nil)
	taken := map[string]string{}
	quit, _ := shortcutByID(quitID)
	others := slices.DeleteFunc(slices.Clone(shortcuts), func(s shortcut) bool { return s.id == quitID })
	for _, s := range append([]shortcut{quit}, others...) {
		ks, ok := keys[s.id]
		good := []string{}
		for _, raw := range ks {
			k, err := parseKey(raw)
			switch {
			case err != nil:
				wrong = append(wrong, "shortcut "+s.id+": "+err.Error())
			case fixedKeys[k] != "":
				wrong = append(wrong, fmt.Sprintf("shortcut %s: %s always %s", s.id, keyLabel(k), fixedKeys[k]))
			case taken[k] != "" && taken[k] != s.id:
				wrong = append(wrong, fmt.Sprintf("shortcut %s: %s is the key for %s", s.id, keyLabel(k), taken[k]))
			case taken[k] == "":
				taken[k] = s.id
				good = append(good, k)
			}
		}
		switch {
		case len(good) > 0:
			custom[s.id] = good
		case s.id == quitID:
			if ok && len(ks) == 0 {
				wrong = append(wrong, "shortcut quit: it needs a key")
			}
			for _, k := range s.ownKeys() {
				taken[k] = quitID
			}
		case ok && len(ks) == 0:
			custom[s.id] = good // turned off
		} // otherwise nothing usable: its own keys
	}
	for _, id := range slices.Sorted(maps.Keys(keys)) {
		if _, ok := shortcutByID(id); !ok {
			wrong = append(wrong, "no shortcut is named “"+id+"”")
		}
	}
	return custom, wrong
}

// customKeyMap is the key map with the shortcuts in custom (checked by
// readCustom) given their other keys.
func customKeyMap(custom map[string][]string) keyMap {
	k := newKeyMap()
	if len(custom) == 0 {
		return k
	}
	taken := map[string]bool{}
	for _, ks := range custom {
		for _, key := range ks {
			taken[key] = true
		}
	}
	k.colors = map[string]string{}
	var marks bool // whether a range is marked with other keys
	for _, s := range shortcuts {
		own := s.keysIn(&k)
		keys, ok := custom[s.id]
		if !ok {
			keys = slices.DeleteFunc(slices.Clone(own), func(k string) bool { return taken[k] })
		}
		if slices.Equal(keys, own) {
			continue
		}
		if len(keys) == 0 {
			keys = nil // which turns a binding off
		}
		b := s.binding(&k)
		labels := make([]string, len(keys))
		for i, key := range keys {
			labels[i] = keyLabel(key)
		}
		if s.id == "top" { // g g is there too
			labels = append([]string{"gg"}, labels...)
		}
		desc, color := b.Help().Desc, firstKey(b.Help().Key)
		*b = key.NewBinding(key.WithKeys(keys...), key.WithHelp(strings.Join(labels, " "), desc))
		if len(labels) > 0 {
			k.colors[labels[0]] = color
		}
		marks = marks || s.id == "mark_down" || s.id == "mark_up"
	}
	// What other bindings say or repeat of these.
	k.AddHere.SetKeys(k.AddSubtask.Keys()...)
	k.AddHere.SetHelp(k.AddSubtask.Help().Key, k.AddHere.Help().Desc)
	k.GoSettings.SetHelp(strings.TrimSpace("gs "+k.Settings.Help().Key), k.GoSettings.Help().Desc)
	if marks {
		if label := k.MarkDown.Help().Key; label == newKeyMap().MarkDown.Help().Key {
			k.MarkDown.SetHelp("shift+↓", "mark down") // it says both
		} else {
			k.MarkDown.SetHelp(label, "mark down")
		}
		k.marksApart = true
	}
	return k
}

// keyLabel is a key as the screen shows it.
func keyLabel(k string) string {
	mods, name := "", k
	if i := strings.LastIndex(k[:max(0, len(k)-1)], "+"); i >= 0 {
		mods, name = k[:i+1], k[i+1:]
	}
	switch name {
	case "up":
		name = "↑"
	case "down":
		name = "↓"
	case "left":
		name = "←"
	case "right":
		name = "→"
	case "delete":
		name = "del"
	case "pgdown":
		name = "pgdn"
	default:
		if namedKeys[name] && name[0] == 'f' {
			name = strings.ToUpper(name)
		}
	}
	return mods + name
}

func firstKey(keys string) string {
	first, _, _ := strings.Cut(keys, " ")
	return first
}

// keyName is the main key of b, for a message that says what to press.
func keyName(b key.Binding) string {
	if k := firstKey(b.Help().Key); k != "" {
		return k
	}
	return "(no key)"
}

// owner is the other shortcut that has the key k now.
func (m *Model) owner(k, id string) (shortcut, bool) {
	for _, s := range shortcuts {
		if s.id != id && slices.Contains(s.keysIn(&m.keys), k) {
			return s, true
		}
	}
	return shortcut{}, false
}

// setShortcut gives s the keys, or its own again when they are nil, and
// keeps that in the config file. A key that the config gave to another
// shortcut is taken from it.
func (m *Model) setShortcut(s shortcut, keys []string) error {
	custom := maps.Clone(m.custom)
	if keys != nil && slices.Equal(keys, s.ownKeys()) {
		keys = nil
	}
	changed := []string{s.id}
	if keys == nil {
		delete(custom, s.id)
	} else {
		custom[s.id] = keys
		for id, ks := range custom {
			if id != s.id && slices.ContainsFunc(ks, func(k string) bool { return slices.Contains(keys, k) }) {
				custom[id] = slices.DeleteFunc(slices.Clone(ks), func(k string) bool { return slices.Contains(keys, k) })
				// First, so that no two ever have the key in the file.
				changed = append([]string{id}, changed...)
			}
		}
	}
	m.custom = custom
	m.keys = customKeyMap(custom)
	if m.opt.SaveKeys == nil {
		return nil
	}
	for _, id := range changed {
		if err := m.opt.SaveKeys(id, custom[id]); err != nil {
			return err
		}
	}
	return nil
}

// openShortcuts lists the shortcuts and their keys.
func (m *Model) openShortcuts() tea.Cmd {
	m.shortSel, m.shortKey = 0, ""
	m.note("", false)
	return m.startInput(modeShortcuts, "", "type to find a shortcut, or its key")
}

// note says s under the list of shortcuts; no is for what can't be.
func (m *Model) note(s string, no bool) { m.shortNote, m.shortNoteNo = s, no }

// foundShortcuts are the shortcuts that have what is typed as a key, then
// those whose name starts with it, then those whose name has it.
func (m Model) foundShortcuts() []shortcut {
	typed := strings.TrimSpace(m.input.Value())
	q := strings.ToLower(typed)
	if q == "" {
		return shortcuts
	}
	var byKey, starts, has []shortcut
	for _, s := range shortcuts {
		labels := strings.Fields(s.binding(&m.keys).Help().Key)
		isKey := func(l string) bool { return l == typed || len(q) > 1 && strings.ToLower(l) == q }
		switch {
		case slices.ContainsFunc(labels, isKey):
			byKey = append(byKey, s)
		case strings.HasPrefix(s.name, q):
			starts = append(starts, s)
		case strings.Contains(s.name, q):
			has = append(has, s)
		}
	}
	return slices.Concat(byKey, starts, has)
}

func (m Model) updateShortcuts(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	found := m.foundShortcuts()
	m.shortSel = max(min(m.shortSel, len(found)-1), 0)
	switch msg.String() {
	case "esc", "ctrl+c":
		m.endInput()
		m.openSettings()
	case "up", "ctrl+p", "shift+tab":
		m.shortSel = max(m.shortSel-1, 0)
		m.note("", false)
	case "down", "ctrl+n", "tab":
		m.shortSel = max(min(m.shortSel+1, len(found)-1), 0)
		m.note("", false)
	case "enter", "+":
		if len(found) > 0 {
			m.shortAdd, m.shortKey = msg.String() == "+", ""
			m.note("", false)
			m.mode = modeShortcutKey
		}
	case "ctrl+r":
		if len(found) > 0 {
			m.resetShortcut(found[m.shortSel])
		}
	default:
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.shortSel = 0
			m.note("", false)
		}
		m.ensureVisible()
		return m, cmd
	}
	m.ensureVisible()
	return m, nil
}

// resetShortcut gives s its own keys back.
func (m *Model) resetShortcut(s shortcut) {
	if _, ok := m.custom[s.id]; !ok {
		m.note(s.name+" has its own keys already", false)
		return
	}
	if s.id == quitID {
		// Its own key may have gone to another shortcut since.
		for _, k := range s.ownKeys() {
			if o, ok := m.owner(k, s.id); ok {
				m.note(fmt.Sprintf("%s is the key for %s now: change that one first", keyLabel(k), o.name), true)
				return
			}
		}
	}
	if err := m.setShortcut(s, nil); err != nil {
		m.note("it couldn't be saved: "+err.Error(), true)
		return
	}
	for _, k := range s.ownKeys() {
		if o, ok := m.owner(k, s.id); ok {
			m.note(fmt.Sprintf("%s is still the key for %s: change that one to have it back", keyLabel(k), o.name), false)
			return
		}
	}
	m.note(s.name+" has its own keys again", false)
}

// updateShortcutKey takes the key pressed as the shortcut's.
func (m Model) updateShortcutKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	found := m.foundShortcuts()
	s := found[min(m.shortSel, len(found)-1)]
	pressed := msg.String()
	if pressed == "esc" {
		m.mode, m.shortKey = modeShortcuts, ""
		m.note("", false)
		m.ensureVisible()
		return m, nil
	}
	take := m.shortKey != "" && pressed == "enter" // yes, take it from the other
	k := m.shortKey
	if !take {
		m.shortKey = ""
		var err error
		if k, err = parseKey(pressed); err != nil {
			m.note(err.Error()+": press another", true)
			return m, nil
		}
		if does := fixedKeys[k]; does != "" {
			m.note(keyLabel(k)+" always "+does+": press another", true)
			return m, nil
		}
		if o, ok := m.owner(k, s.id); ok {
			if o.id == quitID && len(o.keysIn(&m.keys)) == 1 {
				m.note(keyLabel(k)+" is the only key for quit: give quit another first", true)
				m.ensureVisible()
				return m, nil
			}
			m.shortKey = k // ask first
			m.note("", false)
			m.ensureVisible()
			return m, nil
		}
	}
	var keys []string
	if m.shortAdd {
		keys = s.keysIn(&m.keys)
	}
	if !slices.Contains(keys, k) {
		keys = append(keys, k)
	}
	from, taken := m.owner(k, s.id)
	err := m.setShortcut(s, keys)
	// The same shortcut stays selected, even when the list was found by the
	// key it had.
	if now := m.foundShortcuts(); !slices.ContainsFunc(now, func(f shortcut) bool { return f.id == s.id }) {
		m.input.Reset()
	}
	m.shortSel = slices.IndexFunc(m.foundShortcuts(), func(f shortcut) bool { return f.id == s.id })
	m.mode, m.shortKey = modeShortcuts, ""
	switch {
	case err != nil:
		m.note("it works until you quit, but it couldn't be saved: "+err.Error(), true)
	case taken && len(from.keysIn(&m.keys)) == 0:
		m.note(from.name+" has no key now", false)
	default:
		m.note(s.name+" is now "+strings.Join(strings.Fields(s.binding(&m.keys).Help().Key), " or "), false)
	}
	m.ensureVisible()
	return m, nil
}

// renderShortcuts is the screen's part of the footer: what is typed and the
// shortcuts, each with its keys, then what there is to say.
func (m Model) renderShortcuts(w int) string {
	found := m.foundShortcuts()
	lines := []string{sPrompt.Render("Shortcuts  ") + m.input.View()}
	if len(found) == 0 {
		return strings.Join(append(lines, sDim.Italic(true).Render("   no shortcut matches")), "\n")
	}
	nameW := 0
	for _, s := range shortcuts {
		nameW = max(nameW, lipgloss.Width(s.name))
	}
	sel := min(m.shortSel, len(found)-1)
	start := max(0, min(sel-pickerRows/2, len(found)-pickerRows))
	end := min(len(found), start+pickerRows)
	if start > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", start)))
	}
	for i := start; i < end; i++ {
		s := found[i]
		marker, name := "   ", s.name
		if i == sel {
			marker, name = sBar.Render(" ┃ "), sSelected.Render(s.name)
		}
		label := s.binding(&m.keys).Help().Key
		keys := keycapsIn(m.keys.capStyle(label), label, capOr())
		if i == sel && m.mode == modeShortcutKey {
			switch {
			case !m.shortAdd:
				keys = ""
			case keys != "":
				keys += capOr()
			}
			keys += sPrompt.Render("press a key…")
		} else if keys == "" {
			keys = sDim.Render("no key")
		}
		if _, ok := m.custom[s.id]; ok && (i != sel || m.mode != modeShortcutKey) {
			keys += sDim.Render("  changed")
		}
		row := marker + name + strings.Repeat(" ", nameW-lipgloss.Width(s.name)+3) + keys
		if i == sel {
			row = m.highlight([]string{row}, true, min(w, 72))[0]
		}
		lines = append(lines, row)
	}
	if more := len(found) - end; more > 0 {
		lines = append(lines, sDim.Render(fmt.Sprintf("   … %d more", more)))
	}
	switch {
	case m.shortKey != "":
		o, _ := m.owner(m.shortKey, found[sel].id)
		lines = append(lines, sPrompt.Render("   "+keyLabel(m.shortKey)+" is the key for “"+o.name+"”. Use it for “"+found[sel].name+"” instead?"))
	case m.shortNote != "" && m.shortNoteNo:
		lines = append(lines, "   "+sErr.Render("✗ ")+m.shortNote)
	case m.shortNote != "":
		lines = append(lines, "   "+sOK.Render("✓ ")+m.shortNote)
	}
	return strings.Join(lines, "\n")
}
