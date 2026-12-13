package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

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
