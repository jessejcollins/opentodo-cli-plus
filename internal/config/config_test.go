package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadPrecedence(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	p := write(t, `server = "https://todo.example.com"
token = "ot_file"
upcoming_days = 7
refresh_interval = "0"
`, 0o600)
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Token != "ot_file" || r.UpcomingDays != 7 || r.RefreshInterval != 0 || r.QuickAdd != "auto" {
		t.Fatalf("got %+v", r)
	}
	t.Setenv(EnvToken, "ot_env")
	t.Setenv(EnvServer, "https://other.example.com")
	r, err = Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Token != "ot_env" || r.Server != "https://other.example.com" {
		t.Fatalf("env did not win: %+v", r)
	}
}

func TestTokenCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	p := write(t, `server = "https://todo.example.com"
token_command = "printf 'ot_cmd\nsecond line\n'"
`, 0o644)
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Token != "ot_cmd" || len(r.Warnings) != 0 {
		t.Fatalf("got %+v", r)
	}
	if r.RefreshInterval != 2*time.Minute || r.UpcomingDays != 14 {
		t.Fatalf("defaults: %+v", r)
	}
}

func TestWarnsOnReadableTokenFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix permissions")
	}
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	p := write(t, "server = \"https://x.example\"\ntoken = \"ot_x\"\n", 0o644)
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "chmod 600") {
		t.Fatalf("warnings = %v", r.Warnings)
	}
}

func TestMissingSettings(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	if _, err := Load(filepath.Join(t.TempDir(), "none.toml")); err == nil || !strings.Contains(err.Error(), "otclip init") {
		t.Fatalf("err = %v", err)
	}
	p := write(t, "server = \"https://x.example\"\n", 0o600)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "no API token") {
		t.Fatalf("err = %v", err)
	}
	p = write(t, "server = \"https://x.example\"\ntoken = \"x\"\nquick_add = \"magic\"\n", 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("accepted an unknown quick_add")
	}
}

func TestWriteIsPrivate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "otclip", "config.toml")
	if err := Write(p, Config{Server: "https://x.example", Token: "ot_x"}); err != nil {
		t.Fatal(err)
	}
	c, err := Read(p)
	if err != nil || c.Token != "ot_x" {
		t.Fatalf("read back %+v, %v", c, err)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", fi.Mode().Perm())
	}
}

func TestWeekStart(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "ot_env")
	for value, want := range map[string]time.Weekday{"": time.Monday, "mon": time.Monday, "sun": time.Sunday, "Saturday": time.Saturday} {
		body := "server = \"https://todo.example.com\"\n"
		if value != "" {
			body += "week_start = \"" + value + "\"\n"
		}
		r, err := Load(write(t, body, 0o600))
		if err != nil {
			t.Fatalf("week_start %q: %v", value, err)
		}
		if r.WeekStart != want {
			t.Errorf("week_start %q: got %v, want %v", value, r.WeekStart, want)
		}
	}
	if _, err := Load(write(t, "server = \"https://todo.example.com\"\nweek_start = \"wed\"\n", 0o600)); err == nil ||
		!strings.Contains(err.Error(), "week_start must be mon, sun or sat") {
		t.Errorf("week_start = wed: %v", err)
	}
}

func TestSelfUpdate(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "ot_env")
	for line, want := range map[string]bool{"": true, "self_update = true\n": true, "self_update = false\n": false} {
		r, err := Load(write(t, "server = \"https://todo.example.com\"\n"+line, 0o600))
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if r.SelfUpdate != want {
			t.Errorf("%q: self-update is %v, want %v", line, r.SelfUpdate, want)
		}
	}
}

func TestUpdateCheck(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "ot_env")
	for line, want := range map[string]bool{"": true, "update_check = true\n": true, "update_check = false\n": false} {
		r, err := Load(write(t, "server = \"https://todo.example.com\"\n"+line, 0o600))
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		if r.UpdateCheck != want {
			t.Errorf("%q: update check is %v, want %v", line, r.UpdateCheck, want)
		}
	}
}

func TestSetKeepsTheRestOfTheFile(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	const before = `# my otclip settings
server = "https://todo.example.com"

# from the password manager
token_command = "echo ot_cmd"
upcoming_days = 7 # a week
`
	p := write(t, before, 0o600)
	if err := Set(p, "theme", "tokyo-night"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if want := before + "theme = \"tokyo-night\"\n"; string(data) != want {
		t.Fatalf("after adding:\n%s\nwant:\n%s", data, want)
	}
	// Setting it again replaces the line where it stands.
	if err := Set(p, "theme", "nord"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(p)
	if n := strings.Count(string(data), "theme ="); n != 1 || !strings.Contains(string(data), `theme = "nord"`) ||
		!strings.Contains(string(data), "# from the password manager") || !strings.Contains(string(data), "upcoming_days = 7 # a week") {
		t.Fatalf("after replacing:\n%s", data)
	}
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Theme != "nord" || r.UpcomingDays != 7 || r.Token != "ot_cmd" || r.Server != "https://todo.example.com" {
		t.Errorf("loaded %+v", r)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode is now %v", fi.Mode().Perm())
		}
	}
}

func TestSetCreatesTheFileAndRefusesBadNames(t *testing.T) {
	p := filepath.Join(t.TempDir(), "otclip", "config.toml")
	if err := Set(p, "theme", `a "quoted" name`); err != nil {
		t.Fatal(err)
	}
	c, err := Read(p)
	if err != nil || c.Theme != `a "quoted" name` {
		t.Fatalf("read back %q, %v", c.Theme, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("a new config file has mode %v", fi.Mode().Perm())
		}
	}
	for _, key := range []string{"", "the me", "theme]", "a=b"} {
		if err := Set(p, key, "x"); err == nil {
			t.Errorf("Set(%q) was accepted", key)
		}
	}
	// A setting goes before a table, where top-level keys belong.
	p2 := write(t, "server = \"https://todo.example.com\"\n[extra]\nname = \"x\"\n", 0o600)
	if err := Set(p2, "theme", "dracula"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p2)
	if want := "server = \"https://todo.example.com\"\ntheme = \"dracula\"\n[extra]\nname = \"x\"\n"; string(data) != want {
		t.Errorf("with a table:\n%s", data)
	}
}

func TestSetOnAndOff(t *testing.T) {
	p := write(t, "server = \"https://todo.example.com\"\ntoken = \"ot_x\"\n", 0o600)
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	for _, on := range []bool{true, false, true} {
		if err := Set(p, "accessibility", on); err != nil {
			t.Fatal(err)
		}
		r, err := Load(p)
		if err != nil || r.Accessibility != on {
			t.Fatalf("set to %v, loaded %+v, %v", on, r, err)
		}
	}
	data, _ := os.ReadFile(p)
	if n := strings.Count(string(data), "accessibility = true\n"); n != 1 {
		t.Errorf("the file:\n%s", data)
	}
	if err := Set(p, "accessibility", 3); err == nil {
		t.Error("a number was accepted")
	}
}

func TestNothingToConnectWithIsASetupError(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	var setup *SetupError
	// No file at all, and a file with a server but no token.
	_, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	if !errors.As(err, &setup) || !strings.Contains(err.Error(), "no server configured") {
		t.Errorf("no config: %v", err)
	}
	_, err = Load(write(t, "server = \"https://todo.example.com\"\n", 0o600))
	if !errors.As(err, &setup) || !strings.Contains(err.Error(), "no API token") {
		t.Errorf("no token: %v", err)
	}
	// A mistake in the file is not something the setup would fix.
	_, err = Load(write(t, "server = \"https://todo.example.com\"\nquick_add = \"maybe\"\n", 0o600))
	if err == nil || errors.As(err, &setup) {
		t.Errorf("a bad value: %v", err)
	}
}

// token_command runs as you, so it doesn't run from a config file anyone can
// change, and a group-writable one gets a warning.
func TestTokenCommandNeedsAPrivateConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("server = \"https://todo.example.com\"\ntoken_command = \"echo ot_x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvToken, "")
	t.Setenv(EnvServer, "")
	if _, err := Load(path); err != nil {
		t.Fatalf("a private config: %v", err)
	}
	os.Chmod(path, 0o620)
	r, err := Load(path)
	if err != nil || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "group") {
		t.Fatalf("a group-writable config: %v %v", err, r)
	}
	os.Chmod(path, 0o602)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "not running token_command") {
		t.Fatalf("a world-writable config ran token_command: %v", err)
	}
}

func TestAssistant(t *testing.T) {
	t.Setenv(EnvToken, "ot_x")
	const base = "server = \"https://todo.example.com\"\n"
	for line, want := range map[string]bool{"": false, `assistant = "off"`: false, `assistant = "Claude"`: true} {
		if c, err := Load(write(t, base+line+"\n", 0o600)); err != nil || c.Assistant != want {
			t.Errorf("%q: %+v, %v", line, c, err)
		}
	}
	for _, line := range []string{`assistant = "other"`, `assistant_model = "--dangerous"`, `assistant_effort = "lots"`} {
		if _, err := Load(write(t, base+line+"\n", 0o600)); err == nil {
			t.Errorf("%q was accepted", line)
		}
	}
	// As the settings write them: a choice, then the default again.
	path := write(t, base, 0o600)
	for _, want := range []string{"high", ""} {
		if err := Set(path, "assistant_effort", want); err != nil {
			t.Fatal(err)
		}
		if err := Set(path, "assistant_model", want); err != nil {
			t.Fatal(err)
		}
		if c, err := Load(path); err != nil || c.AssistantEffort != want || c.AssistantModel != want {
			t.Errorf("%q: %+v, %v", want, c, err)
		}
	}
}
