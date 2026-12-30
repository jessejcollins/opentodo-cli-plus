package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func TestNewerVersionIsAnnounced(t *testing.T) {
	const url = "https://github.com/jessejcollins/opentodo-cli-plus/releases/latest"
	asked := 0
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5", UpdateURL: url,
		CheckUpdate: func(context.Context) (string, error) { asked++; return "0.0.6", nil }})
	h.send(tea.WindowSizeMsg{Width: 140, Height: 40})

	// Said once at the bottom, and kept in the header.
	s := h.screen()
	for _, want := range []string{"otclip 0.0.6 is available (this is 0.0.5): " + url, "↑ 0.0.6 available"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q:\n%s", want, s)
		}
	}
	if !h.listed("Pay rent") {
		t.Errorf("the check got in the way of the tasks:\n%s", s)
	}
	// The help says it under the version.
	h.send(clearStatusMsg{seq: h.model().statusSeq})
	if strings.Contains(h.screen(), "is available") {
		t.Fatalf("the notice didn't clear:\n%s", h.screen())
	}
	h.key("?")
	// The version it runs is on the line above, so the notice leaves it out.
	if s := h.screen(); !strings.Contains(s, "otclip 0.0.5") || !strings.Contains(s, "otclip 0.0.6 is available: "+url) ||
		strings.Contains(s, "this is 0.0.5") {
		t.Errorf("the help doesn't say so:\n%s", s)
	}
	// It is asked once, not at every refresh.
	h.key("?", "ctrl+r", "ctrl+r")
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}
}

// The ? list asks again each time it opens, at most once a minute, so a
// release that comes out while otclip runs shows there, and is offered once
// the list closes.
func TestHelpChecksAgain(t *testing.T) {
	for _, offer := range []bool{false, true} {
		var mu sync.Mutex
		asked, latest := 0, ""
		check := func(context.Context) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			asked++
			return latest, nil
		}
		release := func(v string) {
			mu.Lock()
			defer mu.Unlock()
			latest = v
		}
		times := func() int {
			mu.Lock()
			defer mu.Unlock()
			return asked
		}
		h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5", CheckUpdate: check, OfferUpdate: offer})
		h.send(tea.WindowSizeMsg{Width: 140, Height: 40})
		clock := now
		m := h.model()
		m.opt.Now = func() time.Time { return clock }
		h.m = m
		later := func() { clock = clock.Add(updateRecheck) }
		if times() != 1 {
			t.Fatalf("offer=%v: asked %d times at startup", offer, times())
		}

		// Within a minute of the last check, ? doesn't ask.
		h.key("?", "?")
		if times() != 1 {
			t.Errorf("offer=%v: asked %d times", offer, times())
		}
		// Later, it does, and the list says what it found.
		release("0.0.6")
		later()
		h.key("?")
		s := h.screen()
		if times() != 2 || !strings.Contains(s, "otclip 0.0.6 is available") || !strings.Contains(s, "↑ 0.0.6 available") {
			t.Fatalf("offer=%v: asked %d times:\n%s", offer, times(), s)
		}
		// The list stays, and nothing else is said over it.
		if m := h.model(); !m.showHelp || m.mode != modeNormal || m.status != "" {
			t.Errorf("offer=%v: the list was pushed aside:\n%s", offer, s)
		}
		h.key("?")
		if got := strings.Contains(h.screen(), "Update now?"); got != offer {
			t.Errorf("offer=%v: offered when the list closed: %v\n%s", offer, got, h.screen())
		}
		if !offer {
			continue
		}
		h.key("n")
		h.send(clearStatusMsg{seq: h.model().statusSeq})

		// The same release isn't offered again; a newer one is, and esc
		// closes the list as ? does.
		later()
		h.key("?", "?")
		if times() != 3 || h.model().mode != modeNormal {
			t.Errorf("asked %d times; offered again:\n%s", times(), h.screen())
		}
		release("0.0.7")
		later()
		h.key("?")
		if times() != 4 || h.model().mode != modeNormal {
			t.Fatalf("asked %d times; offered over the list:\n%s", times(), h.screen())
		}
		h.key("esc")
		if s := h.screen(); !strings.Contains(s, "otclip 0.0.7 is available (this is 0.0.5). Update now?") {
			t.Errorf("0.0.7 not offered:\n%s", s)
		}
	}

	// Turned off, ? doesn't ask.
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5"})
	h.key("?")
	if s := h.screen(); !strings.Contains(s, "otclip 0.0.5") || strings.Contains(s, "available") {
		t.Errorf("with no check:\n%s", s)
	}
}

func TestNoNoticeWhenUpToDateOrOffline(t *testing.T) {
	for name, check := range map[string]func(context.Context) (string, error){
		"up to date": func(context.Context) (string, error) { return "", nil },
		"offline":    func(context.Context) (string, error) { return "", errors.New("no route to host") },
		"turned off": nil,
	} {
		h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5", CheckUpdate: check})
		h.key("?")
		s := h.screen()
		if strings.Contains(s, "available") || strings.Contains(s, "no route") {
			t.Errorf("%s: a notice is shown:\n%s", name, s)
		}
		if !strings.Contains(s, "otclip 0.0.5") || !h.listed("Pay rent") {
			t.Errorf("%s: the screen is not as usual:\n%s", name, s)
		}
	}
}

func TestUpdateNoticeLeavesWarningsAlone(t *testing.T) {
	// A warning shown at startup stays; the header still tells of the update.
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5", Warnings: []string{"config is readable by others"},
		CheckUpdate: func(context.Context) (string, error) { return "0.0.6", nil }})
	s := h.screen()
	if !strings.Contains(s, "config is readable by others") || strings.Contains(s, "is available") || !strings.Contains(s, "↑ 0.0.6 available") {
		t.Errorf("warning and update notice:\n%s", s)
	}
}

func offering(t *testing.T, ui Options) *harness {
	t.Helper()
	ui.Version, ui.OfferUpdate = "0.0.5", true
	ui.CheckUpdate = func(context.Context) (string, error) { return "0.0.6", nil }
	h := newHarnessWith(t, false, fakeserver.Options{}, ui)
	h.send(tea.WindowSizeMsg{Width: 140, Height: 40})
	return h
}

func TestNewerVersionIsOffered(t *testing.T) {
	h := offering(t, Options{})
	s := h.screen()
	if !strings.Contains(s, "otclip 0.0.6 is available (this is 0.0.5). Update now?") ||
		!strings.Contains(s, "update and restart otclip") || !h.listed("Pay rent") {
		t.Fatalf("no offer:\n%s", s)
	}
	// y quits, and says what to install.
	m, cmd := h.m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil {
		t.Fatal("y didn't quit")
	}
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Fatal("y didn't quit")
	}
	if got := m.(Model).UpdateTo(); got != "0.0.6" {
		t.Errorf("UpdateTo is %q", got)
	}
}

func TestUpdateOfferDeclined(t *testing.T) {
	h := offering(t, Options{})
	h.key("n")
	m := h.model()
	if m.mode != modeNormal || m.UpdateTo() != "" {
		t.Fatalf("mode %v, UpdateTo %q", m.mode, m.UpdateTo())
	}
	s := h.screen()
	if !strings.Contains(s, "otclip update") || !strings.Contains(s, "↑ 0.0.6 available") {
		t.Errorf("declining doesn't say how to update later:\n%s", s)
	}
	// It is offered once.
	h.send(clearStatusMsg{seq: h.model().statusSeq})
	if h.model().mode != modeNormal {
		t.Error("offered again")
	}
}

func TestUpdateOfferWaitsForAWarning(t *testing.T) {
	h := offering(t, Options{Warnings: []string{"config is readable by others"}})
	if s := h.screen(); !strings.Contains(s, "config is readable by others") || strings.Contains(s, "Update now?") {
		t.Fatalf("the offer pushed the warning aside:\n%s", s)
	}
	h.send(clearStatusMsg{seq: h.model().statusSeq})
	if s := h.screen(); !strings.Contains(s, "Update now?") {
		t.Errorf("not offered once the warning cleared:\n%s", s)
	}
}

func TestNoOfferWhenItCantUpdate(t *testing.T) {
	h := newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5",
		CheckUpdate: func(context.Context) (string, error) { return "0.0.6", nil }})
	if s := h.screen(); strings.Contains(s, "Update now?") || h.model().mode != modeNormal {
		t.Errorf("offered without OfferUpdate:\n%s", s)
	}
}

// With Self-update off, a newer release is only announced; turning it on
// offers it once the settings close, and the choice is saved.
func TestSelfUpdateSetting(t *testing.T) {
	var saved []string
	h := offering(t, Options{NoSelfUpdate: true, SaveSetting: func(key string, value any) error {
		saved = append(saved, fmt.Sprintf("%s=%v", key, value))
		return nil
	}})
	s := h.screen()
	if strings.Contains(s, "Update now?") || !strings.Contains(s, "otclip 0.0.6 is available (this is 0.0.5)") ||
		!strings.Contains(s, "↑ 0.0.6 available") || h.model().mode != modeNormal {
		t.Fatalf("with Self-update off:\n%s", s)
	}
	h.key(",", "down", "down", "down", "down")
	if s := h.screen(); !strings.Contains(s, "Self-update     off") || !strings.Contains(s, "only say a new release is out") {
		t.Fatalf("the settings:\n%s", s)
	}
	h.key("enter")
	if s := h.screen(); !strings.Contains(s, "Self-update     on") || strings.Contains(s, "Update now?") {
		t.Errorf("turned on, with the settings open:\n%s", s)
	}
	h.key("esc")
	h.send(clearStatusMsg{seq: h.model().statusSeq}) // the notice goes first
	if s := h.screen(); !strings.Contains(s, "Update now?") {
		t.Errorf("not offered when the settings closed:\n%s", s)
	}
	h.key("n", ",", "enter", "enter", "esc")
	if s := h.screen(); strings.Contains(s, "Update now?") {
		t.Errorf("offered twice:\n%s", s)
	}
	if got := strings.Join(saved, " "); got != "self_update=true self_update=false self_update=true" {
		t.Errorf("saved %q", got)
	}

	// Turned off while the offer waits for a warning, it isn't made.
	h = offering(t, Options{Warnings: []string{"config is readable by others"}})
	h.key(",", "down", "down", "down", "enter", "esc")
	h.send(clearStatusMsg{seq: h.model().statusSeq})
	if s := h.screen(); strings.Contains(s, "Update now?") {
		t.Errorf("offered after Self-update was turned off:\n%s", s)
	}

	// Where otclip can't replace itself, the row says so.
	h = newHarnessWith(t, false, fakeserver.Options{}, Options{Version: "0.0.5",
		CheckUpdate: func(context.Context) (string, error) { return "", nil }})
	h.key(",", "down", "down", "down")
	if s := h.screen(); !strings.Contains(s, "this otclip can't replace itself") {
		t.Errorf("the row:\n%s", s)
	}
}
