package main

import "testing"

func TestPauseBeforeExit(t *testing.T) {
	for _, c := range []struct {
		alone bool
		cmd   string
		code  int
		want  bool
	}{
		// From a shell the output stays on screen: never pause.
		{false, "", 0, false},
		{false, "", 1, false},
		{false, "status", 0, false},
		// In a window of its own: after an error, and after a command that
		// printed something. Not after leaving the task list.
		{true, "", 0, false},
		{true, "", 1, true},
		{true, "", 2, true},
		{true, "status", 0, true},
		{true, "status", 1, true},
		{true, "help", 0, true},
	} {
		if got := pauseBeforeExit(c.alone, c.cmd, c.code); got != c.want {
			t.Errorf("pauseBeforeExit(%v, %q, %d) = %v, want %v", c.alone, c.cmd, c.code, got, c.want)
		}
	}
}

func TestRunReturnsTheCommandAndItsCode(t *testing.T) {
	for _, c := range []struct {
		args []string
		cmd  string
		code int
	}{
		{[]string{"version"}, "version", 0},
		{[]string{"help"}, "help", 0},
		{[]string{"--help"}, "help", 0},
		{[]string{"nonsense"}, "nonsense", 2},
		{[]string{"--no-such-flag"}, "", 2},
	} {
		if cmd, code := run(c.args, false); cmd != c.cmd || code != c.code {
			t.Errorf("run(%v) = %q, %d, want %q, %d", c.args, cmd, code, c.cmd, c.code)
		}
	}
	// Nothing to connect with: an error, and no setup offered from a shell.
	t.Setenv("OTCLIP_CONFIG", t.TempDir()+"/none.toml")
	t.Setenv("OPENTODO_SERVER", "")
	t.Setenv("OPENTODO_TOKEN", "")
	if cmd, code := run(nil, false); cmd != "" || code != 1 {
		t.Errorf("run with no config = %q, %d, want an error", cmd, code)
	}
}
