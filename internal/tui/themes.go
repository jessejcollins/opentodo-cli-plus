package tui

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// Theme is the colours of the whole interface.
//
// The default, Terminal, leaves the terminal's own background and text
// colour alone and draws with its sixteen ANSI colours, so it follows
// whatever scheme the terminal has. Every other theme is a published editor
// palette: it paints the background and text too, so it looks the same in
// any terminal. They are the palettes OpenTodo ships in its own catalogue.
type Theme struct {
	ID    string // as written in the config file, e.g. "tokyo-night"
	Name  string
	By    string // whose palette it is
	Light bool

	// Bg and Fg are the screen's background and text. nil (the Terminal
	// theme) leaves the terminal's own.
	Bg, Fg color.Color
	// Surface is a raised background: the selected row. Dim is quiet text.
	Surface, Dim color.Color
	// The hues. Accent is the brand colour: tabs, prompts, the selection bar.
	Red, Orange, Yellow, Green, Cyan, Blue, Purple, Pink, Accent color.Color
}

// DefaultTheme is the theme used when none is chosen.
const DefaultTheme = "terminal"

func hex(s string) color.Color { return lipgloss.Color(s) }

// themes is every theme, in the order the picker lists them: the default,
// then dark palettes, then light ones, each by name.
var themes = []Theme{
	{ID: DefaultTheme, Name: "Terminal"},

	{ID: "catppuccin-mocha", Name: "Catppuccin Mocha", By: "Catppuccin",
		Bg: hex("#1e1e2e"), Fg: hex("#cdd6f4"), Surface: hex("#313244"), Dim: hex("#7f849c"),
		Red: hex("#f38ba8"), Orange: hex("#fab387"), Yellow: hex("#f9e2af"), Green: hex("#a6e3a1"),
		Cyan: hex("#89dceb"), Blue: hex("#89b4fa"), Purple: hex("#cba6f7"), Pink: hex("#f5c2e7"), Accent: hex("#cba6f7")},
	{ID: "dracula", Name: "Dracula", By: "Dracula Theme",
		Bg: hex("#282a36"), Fg: hex("#f8f8f2"), Surface: hex("#44475a"), Dim: hex("#6272a4"),
		Red: hex("#ff5555"), Orange: hex("#ffb86c"), Yellow: hex("#f1fa8c"), Green: hex("#50fa7b"),
		Cyan: hex("#8be9fd"), Blue: hex("#bd93f9"), Purple: hex("#bd93f9"), Pink: hex("#ff79c6"), Accent: hex("#bd93f9")},
	{ID: "gruvbox-dark", Name: "Gruvbox Dark", By: "Pavel Pertsev",
		Bg: hex("#282828"), Fg: hex("#ebdbb2"), Surface: hex("#3c3836"), Dim: hex("#928374"),
		Red: hex("#fb4934"), Orange: hex("#fe8019"), Yellow: hex("#fabd2f"), Green: hex("#b8bb26"),
		Cyan: hex("#8ec07c"), Blue: hex("#83a598"), Purple: hex("#d3869b"), Pink: hex("#d3869b"), Accent: hex("#fe8019")},
	{ID: "nord", Name: "Nord", By: "Sven Greb",
		Bg: hex("#2e3440"), Fg: hex("#d8dee9"), Surface: hex("#3b4252"), Dim: hex("#7b88a1"),
		Red: hex("#bf616a"), Orange: hex("#d08770"), Yellow: hex("#ebcb8b"), Green: hex("#a3be8c"),
		Cyan: hex("#88c0d0"), Blue: hex("#81a1c1"), Purple: hex("#b48ead"), Pink: hex("#b48ead"), Accent: hex("#88c0d0")},
	{ID: "one-dark", Name: "One Dark", By: "GitHub Inc. (Atom)",
		Bg: hex("#282c34"), Fg: hex("#abb2bf"), Surface: hex("#3e4451"), Dim: hex("#828997"),
		Red: hex("#e06c75"), Orange: hex("#d19a66"), Yellow: hex("#e5c07b"), Green: hex("#98c379"),
		Cyan: hex("#56b6c2"), Blue: hex("#61afef"), Purple: hex("#c678dd"), Pink: hex("#c678dd"), Accent: hex("#61afef")},
	{ID: "rose-pine", Name: "Rosé Pine", By: "Rosé Pine",
		Bg: hex("#191724"), Fg: hex("#e0def4"), Surface: hex("#403d52"), Dim: hex("#908caa"),
		Red: hex("#eb6f92"), Orange: hex("#ebbcba"), Yellow: hex("#f6c177"), Green: hex("#31748f"),
		Cyan: hex("#9ccfd8"), Blue: hex("#9ccfd8"), Purple: hex("#c4a7e7"), Pink: hex("#ebbcba"), Accent: hex("#c4a7e7")},
	{ID: "solarized-dark", Name: "Solarized Dark", By: "Ethan Schoonover",
		Bg: hex("#002b36"), Fg: hex("#839496"), Surface: hex("#073642"), Dim: hex("#657b83"),
		Red: hex("#dc322f"), Orange: hex("#cb4b16"), Yellow: hex("#b58900"), Green: hex("#859900"),
		Cyan: hex("#2aa198"), Blue: hex("#268bd2"), Purple: hex("#6c71c4"), Pink: hex("#d33682"), Accent: hex("#268bd2")},
	{ID: "tokyo-night", Name: "Tokyo Night", By: "Enkia",
		Bg: hex("#1a1b26"), Fg: hex("#a9b1d6"), Surface: hex("#292e42"), Dim: hex("#787c99"),
		Red: hex("#f7768e"), Orange: hex("#ff9e64"), Yellow: hex("#e0af68"), Green: hex("#9ece6a"),
		Cyan: hex("#7dcfff"), Blue: hex("#7aa2f7"), Purple: hex("#bb9af7"), Pink: hex("#bb9af7"), Accent: hex("#7aa2f7")},

	{ID: "catppuccin-latte", Name: "Catppuccin Latte", By: "Catppuccin", Light: true,
		Bg: hex("#eff1f5"), Fg: hex("#4c4f69"), Surface: hex("#ccd0da"), Dim: hex("#7c7f93"),
		Red: hex("#d20f39"), Orange: hex("#fe640b"), Yellow: hex("#df8e1d"), Green: hex("#40a02b"),
		Cyan: hex("#04a5e5"), Blue: hex("#1e66f5"), Purple: hex("#8839ef"), Pink: hex("#ea76cb"), Accent: hex("#8839ef")},
	{ID: "gruvbox-light", Name: "Gruvbox Light", By: "Pavel Pertsev", Light: true,
		Bg: hex("#fbf1c7"), Fg: hex("#3c3836"), Surface: hex("#ebdbb2"), Dim: hex("#7c6f64"),
		Red: hex("#9d0006"), Orange: hex("#af3a03"), Yellow: hex("#b57614"), Green: hex("#79740e"),
		Cyan: hex("#427b58"), Blue: hex("#076678"), Purple: hex("#8f3f71"), Pink: hex("#8f3f71"), Accent: hex("#af3a03")},
	{ID: "one-light", Name: "One Light", By: "GitHub Inc. (Atom)", Light: true,
		Bg: hex("#fafafa"), Fg: hex("#383a42"), Surface: hex("#e5e5e6"), Dim: hex("#696c77"),
		Red: hex("#e45649"), Orange: hex("#986801"), Yellow: hex("#c18401"), Green: hex("#50a14f"),
		Cyan: hex("#0184bc"), Blue: hex("#4078f2"), Purple: hex("#a626a4"), Pink: hex("#a626a4"), Accent: hex("#4078f2")},
	{ID: "rose-pine-dawn", Name: "Rosé Pine Dawn", By: "Rosé Pine", Light: true,
		Bg: hex("#faf4ed"), Fg: hex("#575279"), Surface: hex("#dfdad9"), Dim: hex("#797593"),
		Red: hex("#b4637a"), Orange: hex("#d7827e"), Yellow: hex("#ea9d34"), Green: hex("#286983"),
		Cyan: hex("#56949f"), Blue: hex("#56949f"), Purple: hex("#907aa9"), Pink: hex("#d7827e"), Accent: hex("#907aa9")},
	{ID: "solarized-light", Name: "Solarized Light", By: "Ethan Schoonover", Light: true,
		Bg: hex("#fdf6e3"), Fg: hex("#657b83"), Surface: hex("#eee8d5"), Dim: hex("#839496"),
		Red: hex("#dc322f"), Orange: hex("#cb4b16"), Yellow: hex("#b58900"), Green: hex("#859900"),
		Cyan: hex("#2aa198"), Blue: hex("#268bd2"), Purple: hex("#6c71c4"), Pink: hex("#d33682"), Accent: hex("#268bd2")},
	{ID: "tokyo-night-light", Name: "Tokyo Night Light", By: "Enkia", Light: true,
		Bg: hex("#d5d6db"), Fg: hex("#343b58"), Surface: hex("#c4c8da"), Dim: hex("#6c6e75"),
		Red: hex("#8c4351"), Orange: hex("#965027"), Yellow: hex("#8f5e15"), Green: hex("#485e30"),
		Cyan: hex("#166775"), Blue: hex("#34548a"), Purple: hex("#5a4a78"), Pink: hex("#5a4a78"), Accent: hex("#34548a")},
}

// Themes lists every theme.
func Themes() []Theme { return themes }

// themeByID finds a theme by its id or name, forgivingly: case, spaces,
// dashes and underscores don't matter ("Tokyo Night", "tokyo_night"). An
// empty id is the default.
func themeByID(id string) (Theme, bool) {
	fold := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.NewReplacer(" ", "", "-", "", "_", "", "é", "e").Replace(s)
		return s
	}
	want := fold(id)
	if want == "" {
		return themes[0], true
	}
	for _, t := range themes {
		if fold(t.ID) == want || fold(t.Name) == want {
			return t, true
		}
	}
	return themes[0], false
}

// painted reports whether the theme sets the screen's own colours.
func (t Theme) painted() bool { return t.Bg != nil && t.Fg != nil }

// kind is "dark" or "light", or for the Terminal theme what it follows.
func (t Theme) kind() string {
	switch {
	case !t.painted():
		return "your terminal's own colours"
	case t.Light:
		return "light"
	}
	return "dark"
}

// luminance is a colour's relative luminance, as WCAG defines it.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		f := float64(v) / 0xffff
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrast is the WCAG contrast ratio of two colours, from 1 to 21.
func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// readableOn picks whichever of a and b reads better on bg.
func readableOn(bg, a, b color.Color) color.Color {
	if contrast(bg, a) >= contrast(bg, b) {
		return a
	}
	return b
}
