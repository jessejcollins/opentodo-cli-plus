package tui

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const padX = 2 // horizontal margin of the whole screen

// The colors and styles of the current theme. applyTheme sets them all, so
// everything drawn after it follows the theme.
var (
	theme Theme

	cRed, cYellow, cBlue, cGreen, cMagenta, cCyan, cDim color.Color

	sApp, sBrand, sTab, sTabActive, sRule, sDim, sGroup, sOverdue, sFocusHead, sCount lipgloss.Style
	sBar, sSelected, sTime, sProject, sLabel, sRecur, sLate, sDone, sPending, sOK     lipgloss.Style
	sGone, sMoving                                                                    lipgloss.Style
	sErr, sPrompt, sChip, sDetails, sKey, sEmpty                                      lipgloss.Style

	// Shortcut bar: each key drawn as a small colored keycap, then its action.
	sKeycap, sKeyDesc, sHelpTitle lipgloss.Style

	prioColor map[int]lipgloss.Style
	chipColor map[string]lipgloss.Style

	// keycapColors gives each action its own color. The other keys (moving
	// around, help) are muted, and undo is quieter still.
	keycapColors                                          map[string]color.Color
	capText, capMuted, capMutedText, capUndo, capUndoText color.Color

	// The selected task's background: the theme's, or for the Terminal theme
	// a shade just off the terminal's own, dark or light.
	selection, selectionOnLight color.Color
)

// The Dracula palette (https://draculatheme.com/contribute#color-palette).
// The Terminal theme draws its keycaps and labels with it: keycaps put dark
// text on these colors, so they read the same on light and dark terminals.
var (
	draculaBackground  = lipgloss.Color("#282a36")
	draculaCurrentLine = lipgloss.Color("#44475a")
	draculaForeground  = lipgloss.Color("#f8f8f2")
	draculaComment     = lipgloss.Color("#6272a4")
	draculaCyan        = lipgloss.Color("#8be9fd")
	draculaGreen       = lipgloss.Color("#50fa7b")
	draculaOrange      = lipgloss.Color("#ffb86c")
	draculaPink        = lipgloss.Color("#ff79c6")
	draculaPurple      = lipgloss.Color("#bd93f9")
	draculaRed         = lipgloss.Color("#ff5555")
	draculaYellow      = lipgloss.Color("#f1fa8c")
)

func init() { applyTheme(themes[0]) }

// applyTheme makes t the theme everything is drawn with.
func applyTheme(t Theme) {
	theme = t

	// What the list is drawn with, and what the keycaps and labels are.
	label, helpTitle := color.Color(draculaPink), color.Color(draculaPurple)
	capGreen, capOrange, capYellow, capPink := color.Color(draculaGreen), color.Color(draculaOrange), color.Color(draculaYellow), color.Color(draculaPink)
	capCyan, capPurple, capRed := color.Color(draculaCyan), color.Color(draculaPurple), color.Color(draculaRed)
	if t.painted() {
		cRed, cYellow, cBlue, cGreen, cMagenta, cCyan, cDim = t.Red, t.Yellow, t.Blue, t.Green, t.Accent, t.Cyan, t.Dim
		label, helpTitle = t.Pink, t.Purple
		capGreen, capOrange, capYellow, capPink, capCyan, capPurple, capRed = t.Green, t.Orange, t.Yellow, t.Pink, t.Cyan, t.Purple, t.Red
		capText = t.Bg // keycap and chip pick per color: see onColor
		capMuted, capMutedText = t.Dim, onColor(t.Dim, t.Bg)
		capUndo, capUndoText = t.Surface, t.Fg
		selection, selectionOnLight = t.Surface, t.Surface
	} else {
		// The 16 ANSI colors, so the list follows the terminal's own scheme
		// (light or dark) instead of fighting it.
		cRed, cYellow, cBlue, cGreen, cMagenta, cCyan, cDim = lipgloss.Red, lipgloss.Yellow, lipgloss.Blue, lipgloss.Green, lipgloss.Magenta, lipgloss.Cyan, lipgloss.BrightBlack
		capText = draculaBackground
		capMuted, capMutedText = draculaComment, draculaForeground
		capUndo, capUndoText = draculaCurrentLine, draculaForeground
		selection, selectionOnLight = lipgloss.Color("#44475a"), lipgloss.Color("#e9e9f0")
	}

	sApp = lipgloss.NewStyle().Padding(1, padX, 0, padX)
	sBrand = lipgloss.NewStyle().Bold(true).Foreground(cMagenta)
	sTab = lipgloss.NewStyle().Padding(0, 1).Foreground(cDim)
	sTabActive = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(cMagenta).Underline(true)
	sRule = lipgloss.NewStyle().Foreground(cDim)
	sDim = lipgloss.NewStyle().Foreground(cDim)
	sGroup = lipgloss.NewStyle().Bold(true)
	sOverdue = lipgloss.NewStyle().Bold(true).Foreground(cRed)
	sFocusHead = lipgloss.NewStyle().Bold(true).Foreground(cYellow)
	sCount = lipgloss.NewStyle().Foreground(cDim)
	sBar = lipgloss.NewStyle().Foreground(cMagenta).Bold(true)
	sSelected = lipgloss.NewStyle().Bold(true)
	sTime = lipgloss.NewStyle().Foreground(cCyan)
	sProject = lipgloss.NewStyle().Foreground(cBlue)
	sLabel = lipgloss.NewStyle().Foreground(label)
	sRecur = lipgloss.NewStyle().Foreground(cMagenta)
	sLate = lipgloss.NewStyle().Foreground(cRed)
	sDone = lipgloss.NewStyle().Foreground(cDim).Strikethrough(true)
	sPending = lipgloss.NewStyle().Foreground(cGreen).Italic(true)
	sGone = lipgloss.NewStyle().Foreground(cRed).Strikethrough(true)
	sMoving = lipgloss.NewStyle().Foreground(cDim).Italic(true)
	sOK = lipgloss.NewStyle().Foreground(cGreen)
	sErr = lipgloss.NewStyle().Foreground(cRed).Bold(true)
	sPrompt = lipgloss.NewStyle().Foreground(cMagenta).Bold(true)
	sChip = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Black)
	sDetails = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cDim).Padding(0, 1)
	sKey = lipgloss.NewStyle().Foreground(cDim).Width(10)
	sEmpty = lipgloss.NewStyle().Foreground(cDim).Italic(true).Padding(1, 2)

	sKeycap = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(capText)
	sKeyDesc = lipgloss.NewStyle().Foreground(cDim)
	sHelpTitle = lipgloss.NewStyle().Bold(true).Foreground(helpTitle).MarginBottom(1)

	keycapColors = map[string]color.Color{
		"c":     capGreen,
		"t":     capOrange,
		"T":     capYellow,
		"K":     capPink,
		"f":     capYellow,
		"F":     capYellow,
		"s":     capCyan,
		"#":     capCyan,
		"m":     capCyan,
		"q":     capPurple,
		"e":     capCyan,
		"1-4":   capOrange,
		"del":   capRed,
		"enter": capGreen,
		"y":     capRed,
	}
	prioColor = map[int]lipgloss.Style{
		1: lipgloss.NewStyle().Foreground(cRed).Bold(true),
		2: lipgloss.NewStyle().Foreground(cYellow).Bold(true),
		3: lipgloss.NewStyle().Foreground(cBlue),
		4: lipgloss.NewStyle().Foreground(cDim),
	}
	chip := func(bg color.Color) lipgloss.Style {
		return sChip.Background(bg).Foreground(onColor(bg, lipgloss.Black))
	}
	chipColor = map[string]lipgloss.Style{
		"due":        chip(cCyan),
		"deadline":   chip(cRed),
		"priority":   chip(cRed),
		"project":    chip(cBlue),
		"label":      chip(cYellow),
		"recurrence": chip(cMagenta),
		"evening":    chip(cMagenta),
		"unmatched":  chip(cDim),
	}
}

// onColor is the text color for a keycap or chip of color bg. A painted
// theme uses whichever of its background and text colors reads better on
// it: dark on a bright hue, light on a deep one. The Terminal theme can't
// know the terminal's colors, so it keeps the fallback.
func onColor(bg, fallback color.Color) color.Color {
	if !theme.painted() {
		return fallback
	}
	best := readableOn(bg, theme.Bg, theme.Fg)
	if contrast(best, bg) < 3.5 {
		// A mid-tone hue that neither reads well on: plain black or white.
		best = readableOn(bg, lipgloss.Color("#000000"), lipgloss.Color("#ffffff"))
	}
	return best
}

// keycap draws one key.
func keycap(k string) string { return capStyle(k).Render(k) }

// keycaps draws the keys of a shortcut, named in keys with a space between,
// each on its own keycap: "L @" is L or @. Side by side on one keycap, they
// read as keys to press together, or one after the other.
func keycaps(keys string) string { return keycapsIn(capStyle(firstKey(keys)), keys, capOr()) }

// capOr is what stands between two keycaps when there is room.
func capOr() string { return sKeyDesc.Render(" or ") }

// keycapsIn draws keys as st, with between between them.
func keycapsIn(st lipgloss.Style, keys, between string) string {
	caps := strings.Fields(keys)
	for i, k := range caps {
		caps[i] = st.Render(k)
	}
	return strings.Join(caps, between)
}

// capStyle is the color of k's keycap.
func capStyle(k string) lipgloss.Style {
	if bg, ok := keycapColors[k]; ok {
		return sKeycap.Foreground(onColor(bg, capText)).Background(bg)
	}
	switch k {
	case "ctrl+z", "^Z", "ctrl+y", "^Y": // undo and redo go together
		return sKeycap.Foreground(capUndoText).Background(capUndo)
	}
	return sKeycap.Foreground(capMutedText).Background(capMuted)
}

// prioKeycap draws the key that sets priority p, on the color of p's circle in
// the list. The Terminal theme can't know its colors, so there it swaps the
// circle's color with the background: it reads as well as the circle does.
func prioKeycap(p int) string {
	c := prioColor[p].GetForeground()
	st := sKeycap.Foreground(onColor(c, capText)).Background(c)
	if !theme.painted() {
		st = sKeycap.Foreground(c).Reverse(true)
	}
	return st.Render(strconv.Itoa(p))
}

// paint gives every line of the screen the theme's background and text
// color across the full width. The lines are already styled, so both are
// set again after every reset inside them. The Terminal theme paints
// nothing: the terminal's own colors show through.
func paint(screen string, w int) string {
	if !theme.painted() {
		return screen
	}
	on := ansi.Style{}.ForegroundColor(theme.Fg).BackgroundColor(theme.Bg).String()
	bg := ansi.Style{}.BackgroundColor(theme.Bg).String()
	fg := ansi.Style{}.ForegroundColor(theme.Fg).String()
	keep := strings.NewReplacer("\x1b[0m", "\x1b[0m"+on, "\x1b[m", "\x1b[m"+on, "\x1b[49m", bg, "\x1b[39m", fg)
	lines := strings.Split(screen, "\n")
	for i, l := range lines {
		if pad := w - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = on + keep.Replace(l) + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
