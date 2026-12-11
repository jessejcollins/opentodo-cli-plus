// Command screenshot renders the README's picture of otclip: the Today view of
// the fake server's encrypted account, just after a task was completed. It
// drives the real interface with key presses and writes the screen, with its
// colours, as ANSI text, which freeze turns into an image:
//
//	go run ./internal/fakeserver/screenshot > today.ansi
//	freeze today.ansi -c docs/freeze.json -o docs/today.svg
//
// scripts/screenshot.sh runs both.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
	"github.com/jessejcollins/opentodo-cli-plus/internal/tui"
)

func main() {
	width := flag.Int("width", 94, "terminal columns")
	height := flag.Int("height", 29, "terminal rows")
	theme := flag.String("theme", "", "the theme to draw with (default: the terminal's colours, shown as Dracula)")
	flag.Parse()

	// A fixed day, so the picture only changes when the interface does.
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	srv, err := fakeserver.New(fakeserver.Options{Today: now, Passphrase: "pw", Iterations: 1000})
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()
	c, err := api.New(srv.URL, fakeserver.Token, "screenshot")
	if err != nil {
		log.Fatal(err)
	}
	me, err := c.Me(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.New(c, me, srv.Key())
	if err != nil {
		log.Fatal(err)
	}

	r := &runner{m: tui.New(tui.Options{
		Store:        st,
		ServerHost:   "todo.example.com",
		UpcomingDays: 14,
		Now:          func() time.Time { return now },
		Theme:        *theme,
	})}
	r.send(tea.WindowSizeMsg{Width: *width, Height: *height})
	r.drain(r.m.Init())
	// Add a task and complete it, so the status line confirms it and u shows,
	// then go back to the top of the list.
	r.keys("q", "Book the plumber")
	r.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	r.keys("c", "gg")

	fmt.Print(dracula("\x1b[0m" + r.m.View().Content))
}

// palette is Dracula's terminal palette: the 16 basic colours, which otclip
// uses for most text so that it follows the terminal's theme, then the
// default foreground. The keycaps already use Dracula.
var palette = [17]string{
	"33;34;44", "255;85;85", "80;250;123", "241;250;140", "189;147;249", "255;121;198", "139;233;253", "248;248;242",
	"98;114;164", "255;110;110", "105;255;148", "255;255;165", "214;172;255", "255;146;223", "164;255;255", "255;255;255",
	"248;248;242",
}

// sgr matches a Select Graphic Rendition escape sequence.
var sgr = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// dracula rewrites the screen's colours for freeze. Basic colours become
// Dracula's, unstyled text gets its foreground, and every escape sequence
// restates the whole style: a terminal keeps the background through a change
// of foreground, but freeze drops it, which would cut the selected row's
// highlight short.
func dracula(screen string) string {
	type style struct{ attrs, fg, bg string }
	var cur style
	return sgr.ReplaceAllStringFunc(screen, func(seq string) string {
		params := strings.Split(sgr.FindStringSubmatch(seq)[1], ";")
		for i := 0; i < len(params); i++ {
			n, _ := strconv.Atoi(params[i])
			switch {
			case params[i] == "" || n == 0:
				cur = style{}
			case n == 38 || n == 48: // 38;5;n or 38;2;r;g;b, kept as is
				end := i + 2
				if i+1 < len(params) && params[i+1] == "2" {
					end = i + 4
				}
				end = min(end, len(params)-1)
				v := strings.Join(params[i:end+1], ";")
				if n == 38 {
					cur.fg = v
				} else {
					cur.bg = v
				}
				i = end
			case n == 39:
				cur.fg = ""
			case n == 49:
				cur.bg = ""
			case n >= 30 && n <= 37:
				cur.fg = "38;2;" + palette[n-30]
			case n >= 90 && n <= 97:
				cur.fg = "38;2;" + palette[n-90+8]
			case n >= 40 && n <= 47:
				cur.bg = "48;2;" + palette[n-40]
			case n >= 100 && n <= 107:
				cur.bg = "48;2;" + palette[n-100+8]
			default: // bold, faint, italic, underline…
				cur.attrs += ";" + params[i]
			}
		}
		out := "\x1b[0" + cur.attrs + ";" + cmp.Or(cur.fg, "38;2;"+palette[16])
		if cur.bg != "" {
			out += ";" + cur.bg
		}
		return out + "m"
	})
}

// runner plays the Bubble Tea runtime: it runs commands and feeds their
// messages back. Timers (status, refresh) and spinner frames are dropped, so
// the status line stays and nothing waits.
type runner struct{ m tea.Model }

func (r *runner) send(msg tea.Msg) {
	var cmd tea.Cmd
	r.m, cmd = r.m.Update(msg)
	r.drain(cmd)
}

func (r *runner) keys(keys ...string) {
	for _, k := range keys {
		for _, ch := range k {
			r.send(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		}
	}
}

func (r *runner) drain(cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		ch := make(chan tea.Msg, 1)
		go func() { ch <- c() }()
		var msg tea.Msg
		select {
		case msg = <-ch:
		case <-time.After(300 * time.Millisecond):
			continue // a timer
		}
		switch msg := msg.(type) {
		case nil, spinner.TickMsg:
			continue
		case tea.BatchMsg:
			queue = append(queue, msg...)
			continue
		}
		var next tea.Cmd
		r.m, next = r.m.Update(msg)
		queue = append(queue, next)
	}
}
