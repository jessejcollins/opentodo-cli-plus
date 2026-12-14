package tui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func TestThemesAreCompleteAndReadable(t *testing.T) {
	if got := len(Themes()); got != 15 {
		t.Errorf("%d themes, want the Terminal theme and OpenTodo's fourteen palettes", got)
	}
	seen := map[string]bool{}
	for _, th := range Themes() {
		if th.ID == "" || th.Name == "" || seen[th.ID] || th.ID != strings.ToLower(th.ID) || strings.ContainsAny(th.ID, " _") {
			t.Errorf("theme %q (%q): bad or repeated id", th.ID, th.Name)
		}
		seen[th.ID] = true
		if got, ok := themeByID(th.ID); !ok || got.ID != th.ID {
			t.Errorf("themeByID(%q) = %q, %v", th.ID, got.ID, ok)
		}
		if got, ok := themeByID(strings.ToUpper(th.Name)); !ok || got.ID != th.ID {
			t.Errorf("a theme isn't found by its name %q", th.Name)
		}
		if th.ID == DefaultTheme {
			if th.painted() || th.By != "" {
				t.Errorf("the Terminal theme sets colors of its own: %+v", th)
			}
			continue
		}
		colors := map[string]color.Color{"Bg": th.Bg, "Fg": th.Fg, "Surface": th.Surface, "Dim": th.Dim, "Red": th.Red,
			"Orange": th.Orange, "Yellow": th.Yellow, "Green": th.Green, "Cyan": th.Cyan, "Blue": th.Blue,
			"Purple": th.Purple, "Pink": th.Pink, "Accent": th.Accent}
		for name, c := range colors {
			if c == nil {
				t.Errorf("%s has no %s", th.Name, name)
			}
		}
		if t.Failed() {
			continue
		}
		if th.By == "" {
			t.Errorf("%s doesn't credit its palette", th.Name)
		}
		if light := luminance(th.Bg) > 0.5; light != th.Light {
			t.Errorf("%s: Light is %v but its background says %v", th.Name, th.Light, light)
		}
		// Text must stand out from the background, quiet text less so, and
		// the selected row must differ from the rest. Solarized's own text
		// is deliberately soft: 4 is as far as it goes, and 2.8 for its
		// secondary text.
		if c := contrast(th.Fg, th.Bg); c < 4 {
			t.Errorf("%s: text on background is %.1f:1", th.Name, c)
		}
		if c := contrast(th.Dim, th.Bg); c < 2.8 {
			t.Errorf("%s: quiet text on background is %.1f:1", th.Name, c)
		}
		if c := contrast(th.Fg, th.Surface); c < 3.5 {
			t.Errorf("%s: text on the selected row is %.1f:1", th.Name, c)
		}
		if th.Surface == th.Bg {
			t.Errorf("%s: the selected row has the background's color", th.Name)
		}
		// Every keycap's letter must be readable on its color.
		applyTheme(th)
		for key, bg := range keycapColors {
			if c := contrast(onColor(bg, capText), bg); c < 3 {
				t.Errorf("%s: keycap %q is %.1f:1", th.Name, key, c)
			}
		}
		if c := contrast(capMutedText, capMuted); c < 3 {
			t.Errorf("%s: the muted keycaps are %.1f:1", th.Name, c)
		}
	}
	applyTheme(themes[0])

	// A name the user might type, and names nothing has.
	for typed, want := range map[string]string{"": "terminal", "Tokyo Night": "tokyo-night", "tokyo_night_light": "tokyo-night-light",
		"ROSE PINE": "rose-pine", "Rosé Pine Dawn": "rose-pine-dawn", "catppuccinmocha": "catppuccin-mocha"} {
		if got, ok := themeByID(typed); !ok || got.ID != want {
			t.Errorf("themeByID(%q) = %q, %v; want %q", typed, got.ID, ok, want)
		}
	}
	if got, ok := themeByID("monokai"); ok || got.ID != DefaultTheme {
		t.Errorf("an unknown theme gave %q, %v", got.ID, ok)
	}
}

func TestSettingsChooseATheme(t *testing.T) {
	t.Cleanup(func() { applyTheme(themes[0]) })
	var saved []string
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{SaveSetting: func(k string, v any) error {
		saved = append(saved, fmt.Sprint(k, "=", v))
		return nil
	}})
	writes := len(h.srv.Writes)
	plain := h.m.View()
	if plain.BackgroundColor != nil || strings.Contains(plain.Content, "48;2;") && theme.painted() {
		t.Fatalf("the default theme paints the screen")
	}

	// , opens the settings, with the theme in use.
	h.key(",")
	if s := h.screen(); h.model().mode != modeSettings || !strings.Contains(s, "Settings") || !strings.Contains(s, "Theme") ||
		!strings.Contains(s, "Terminal  your terminal's own colors") {
		t.Fatalf("settings:\n%s", s)
	}
	// enter lists the themes, each with whose palette it is.
	h.key("enter")
	s := h.screen()
	for _, want := range []string{"✓ Terminal", "Catppuccin Mocha  dark · palette by Catppuccin", "Dracula", "type to filter"} {
		if !strings.Contains(s, want) {
			t.Fatalf("theme list lacks %q:\n%s", want, s)
		}
	}
	// Moving through the list tries each theme on the whole screen.
	h.send(tea.KeyPressMsg{Code: tea.KeyDown})
	if theme.ID != "catppuccin-mocha" {
		t.Fatalf("↓ shows %q", theme.ID)
	}
	v := h.m.View()
	if v.BackgroundColor != theme.Bg || v.ForegroundColor != theme.Fg {
		t.Errorf("the terminal's colors aren't the theme's: %v %v", v.BackgroundColor, v.ForegroundColor)
	}
	on := ansi.Style{}.ForegroundColor(theme.Fg).BackgroundColor(theme.Bg).String()
	for i, line := range strings.Split(v.Content, "\n") {
		if !strings.HasPrefix(line, on) || ansi.StringWidth(line) != 100 {
			t.Fatalf("line %d isn't painted across the screen (width %d): %q", i, ansi.StringWidth(line), line)
		}
	}
	// Typing narrows the list and tries the first match.
	h.key("tokyo")
	if s := h.screen(); theme.ID != "tokyo-night" || !strings.Contains(s, "Tokyo Night Light") || strings.Contains(s, "Dracula") {
		t.Fatalf("typing tokyo shows %q:\n%s", theme.ID, s)
	}
	// esc goes back to the settings with the theme as it was, and saves nothing.
	h.key("esc")
	if m := h.model(); theme.ID != DefaultTheme || m.mode != modeSettings || m.themeID != DefaultTheme || len(saved) != 0 {
		t.Fatalf("after esc: theme %q, mode %v, saved %v", theme.ID, m.mode, saved)
	}
	// enter on a theme uses it and keeps it in the config file.
	h.key("enter", "tokyo")
	h.send(tea.KeyPressMsg{Code: tea.KeyDown})
	h.key("enter")
	if m := h.model(); theme.ID != "tokyo-night-light" || m.themeID != "tokyo-night-light" || m.mode != modeNormal {
		t.Fatalf("after choosing: theme %q, mode %v", theme.ID, m.mode)
	}
	if len(saved) != 1 || saved[0] != "theme=tokyo-night-light" || !strings.Contains(h.screen(), "Theme: Tokyo Night Light") {
		t.Errorf("saved %v:\n%s", saved, h.screen())
	}
	// The settings and the list now show it; esc closes the settings.
	h.key(",")
	if s := h.screen(); !strings.Contains(s, "Tokyo Night Light  light · palette by Enkia") {
		t.Errorf("settings after choosing:\n%s", s)
	}
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "✓ Tokyo Night Light") {
		t.Errorf("the chosen theme isn't ticked:\n%s", s)
	}
	h.key("esc", "esc")
	if h.model().mode != modeNormal || !h.listed("Pay rent") || len(h.srv.Writes) != writes {
		t.Errorf("after closing: mode %v, server writes %v", h.model().mode, h.srv.Writes[writes:])
	}
	// The usual keys still work in a theme.
	h.selectTask("Buy milk")
	h.key("c")
	if h.serverTask("Buy milk")["completed_at"] == nil {
		t.Error("c did nothing in a theme")
	}
}

func TestThemeFromTheConfig(t *testing.T) {
	t.Cleanup(func() { applyTheme(themes[0]) })
	// The theme named in the config is the one otclip starts with.
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Theme: "Dracula"})
	if theme.ID != "dracula" || h.model().themeID != "dracula" || h.m.View().BackgroundColor == nil {
		t.Fatalf("started with %q", theme.ID)
	}
	// Without a place to save it, a chosen theme lasts until otclip quits, and says so.
	h.key(",", "enter", "nord", "enter")
	if s := h.screen(); theme.ID != "nord" || !strings.Contains(s, "Theme: Nord (until you quit") {
		t.Errorf("no config file:\n%s", s)
	}
	// A theme that doesn't exist: the default, and a word about it.
	h = newHarnessWith(t, false, fakeserver.Options{}, Options{Theme: "monokai"})
	if s := h.screen(); theme.ID != DefaultTheme || !strings.Contains(s, "no theme named “monokai”") {
		t.Errorf("unknown theme: %q\n%s", theme.ID, s)
	}
}

func TestUndoAndRedoShareAKeycap(t *testing.T) {
	defer applyTheme(theme)
	for _, th := range themes {
		applyTheme(th)
		for undo, redo := range map[string]string{"ctrl+z": "ctrl+y", "^Z": "^Y"} {
			want := strings.Replace(keycap(undo), undo, redo, 1)
			if got := keycap(redo); got != want || got == strings.Replace(keycap("?"), "?", redo, 1) {
				t.Errorf("%s: %s is %q, want %q", th.ID, redo, got, want)
			}
		}
	}
}

// After p, each number is on the color of the circle it gives a task.
func TestPriorityKeycapsMatchTheCircles(t *testing.T) {
	defer applyTheme(theme)
	for _, th := range themes {
		applyTheme(th)
		seen := map[string]bool{}
		for p := 1; p <= 4; p++ {
			c := prioColor[p].GetForeground()
			got := prioKeycap(p)
			if ansi.Strip(got) != " "+strconv.Itoa(p)+" " || seen[got[:strings.Index(got, " ")]] {
				t.Errorf("%s: p%d is %q", th.ID, p, got)
			}
			seen[got[:strings.Index(got, " ")]] = true
			if !th.painted() {
				if want := lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(c).Reverse(true).Render(strconv.Itoa(p)); got != want {
					t.Errorf("%s: p%d is %q, want %q", th.ID, p, got, want)
				}
				continue
			}
			if want := (ansi.Style{}).BackgroundColor(c).String(); !strings.Contains(got, strings.TrimSuffix(strings.TrimPrefix(want, "\x1b["), "m")) {
				t.Errorf("%s: p%d is %q, not on its circle's color", th.ID, p, got)
			}
			if r := contrast(onColor(c, capText), c); r < 3 {
				t.Errorf("%s: p%d reads at %.1f:1", th.ID, p, r)
			}
		}
	}
}
