package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// The palette uses the 16 ANSI colours, so it follows the terminal's theme
// (light or dark) instead of fighting it.
var (
	cRed     = lipgloss.Red
	cYellow  = lipgloss.Yellow
	cBlue    = lipgloss.Blue
	cGreen   = lipgloss.Green
	cMagenta = lipgloss.Magenta
	cCyan    = lipgloss.Cyan
	cDim     = lipgloss.BrightBlack

	padX = 2 // horizontal margin of the whole screen

	sApp       = lipgloss.NewStyle().Padding(1, padX, 0, padX)
	sBrand     = lipgloss.NewStyle().Bold(true).Foreground(cMagenta)
	sTab       = lipgloss.NewStyle().Padding(0, 1).Foreground(cDim)
	sTabActive = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(cMagenta).Underline(true)
	sRule      = lipgloss.NewStyle().Foreground(cDim)
	sDim       = lipgloss.NewStyle().Foreground(cDim)
	sGroup     = lipgloss.NewStyle().Bold(true)
	sOverdue   = lipgloss.NewStyle().Bold(true).Foreground(cRed)
	sFocusHead = lipgloss.NewStyle().Bold(true).Foreground(cYellow)
	sCount     = lipgloss.NewStyle().Foreground(cDim)
	sBar       = lipgloss.NewStyle().Foreground(cMagenta).Bold(true)
	sSelected  = lipgloss.NewStyle().Bold(true)
	sTime      = lipgloss.NewStyle().Foreground(cCyan)
	sProject   = lipgloss.NewStyle().Foreground(cBlue)
	sLabel     = lipgloss.NewStyle().Foreground(draculaPink)
	sRecur     = lipgloss.NewStyle().Foreground(cMagenta)
	sLate      = lipgloss.NewStyle().Foreground(cRed)
	sDone      = lipgloss.NewStyle().Foreground(cDim).Strikethrough(true)
	sPending   = lipgloss.NewStyle().Foreground(cGreen).Italic(true)
	sOK        = lipgloss.NewStyle().Foreground(cGreen)
	sErr       = lipgloss.NewStyle().Foreground(cRed).Bold(true)
	sPrompt    = lipgloss.NewStyle().Foreground(cMagenta).Bold(true)
	sChip      = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Black)
	sDetails   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cDim).Padding(0, 1)
	sKey       = lipgloss.NewStyle().Foreground(cDim).Width(10)
	sEmpty     = lipgloss.NewStyle().Foreground(cDim).Italic(true).Padding(1, 2)

	// Shortcut bar: each key drawn as a small coloured keycap, then its action.
	sKeycap    = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(draculaBackground)
	sKeyDesc   = lipgloss.NewStyle().Foreground(cDim)
	sHelpTitle = lipgloss.NewStyle().Bold(true).Foreground(draculaPurple).MarginBottom(1)
)

// The Dracula palette (https://draculatheme.com/contribute#color-palette),
// used for the keycaps and labels. Keycaps put dark text on these colours,
// so they read the same on light and dark terminals.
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

// The selected task's background: a shade just off the terminal's own.
var (
	selectionDark  = lipgloss.Color("#44475a")
	selectionLight = lipgloss.Color("#e9e9f0")
)

// keycapColors gives each action its own colour; undo uses Current Line and
// the other keys (moving around, help) the muted Comment colour.
var keycapColors = map[string]color.Color{
	"c":     draculaGreen,
	"t":     draculaOrange,
	"T":     draculaYellow,
	"s":     draculaPink,
	"f":     draculaYellow,
	"m":     draculaCyan,
	"p":     draculaCyan,
	"n":     draculaPurple,
	"e":     draculaCyan,
	"1-4":   draculaOrange,
	"D":     draculaRed,
	"enter": draculaGreen,
	"y":     draculaRed,
}

func keycap(k string) string {
	if bg, ok := keycapColors[k]; ok {
		return sKeycap.Background(bg).Render(k)
	}
	bg := draculaComment
	if k == "u" {
		bg = draculaCurrentLine
	}
	return sKeycap.Foreground(draculaForeground).Background(bg).Render(k)
}

var prioColor = map[int]lipgloss.Style{
	1: lipgloss.NewStyle().Foreground(cRed).Bold(true),
	2: lipgloss.NewStyle().Foreground(cYellow).Bold(true),
	3: lipgloss.NewStyle().Foreground(cBlue),
	4: lipgloss.NewStyle().Foreground(cDim),
}

var chipColor = map[string]lipgloss.Style{
	"due":        sChip.Background(cCyan),
	"deadline":   sChip.Background(cRed),
	"priority":   sChip.Background(cRed),
	"project":    sChip.Background(cBlue),
	"label":      sChip.Background(cYellow),
	"recurrence": sChip.Background(cMagenta),
	"unmatched":  sChip.Background(cDim),
}
