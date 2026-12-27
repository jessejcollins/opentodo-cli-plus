// Package config loads otclip's settings from a TOML file in the user's config
// directory and from environment variables. Secrets never live in this
// repository: the token comes from $OPENTODO_TOKEN, a token_command (a
// password manager, for example) or the user's own config file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Environment variables read by Load.
const (
	EnvServer = "OPENTODO_SERVER"
	EnvToken  = "OPENTODO_TOKEN"
	EnvConfig = "OTCLIP_CONFIG"
)

// Config is the file format.
type Config struct {
	// Server is the OpenTodo server's address, e.g. https://todo.example.com.
	Server string `toml:"server"`
	// Token is an API token (ot_…). Prefer TokenCommand or $OPENTODO_TOKEN.
	Token string `toml:"token,omitempty"`
	// TokenCommand is run through the shell; its trimmed stdout is the token.
	TokenCommand string `toml:"token_command,omitempty"`
	// UpcomingDays is how far ahead the Upcoming view looks (default 14).
	UpcomingDays int `toml:"upcoming_days,omitempty"`
	// RefreshInterval re-fetches tasks in the background, e.g. "2m"; "0" turns it off.
	RefreshInterval string `toml:"refresh_interval,omitempty"`
	// QuickAdd picks the parser for new tasks: "auto" (the server's, except on
	// an encrypted account), "server" or "local".
	QuickAdd string `toml:"quick_add,omitempty"`
	// WeekStart is the first day of the week, for a saved view's "this
	// week": "mon" (the default), "sun" or "sat", as set in OpenTodo.
	WeekStart string `toml:"week_start,omitempty"`
	// UpdateCheck asks GitHub at startup, and when ? opens, whether a newer
	// otclip is out (default true). The check sends nothing about you or
	// your tasks.
	UpdateCheck *bool `toml:"update_check,omitempty"`
	// SelfUpdate offers to install a newer release when the check finds one
	// (default true); false only says it is out. The settings screen writes
	// it. `otclip update` installs either way.
	SelfUpdate *bool `toml:"self_update,omitempty"`
	// Theme is the color theme, by id: "terminal" (the default), or a
	// palette such as "tokyo-night". The settings screen writes it.
	Theme string `toml:"theme,omitempty"`
	// Accessibility shows in words what otclip shows by color alone: a
	// task's priority, as p1 to p4. The settings screen writes it.
	Accessibility bool `toml:"accessibility,omitempty"`
	// Assistant is the AI tool that otclip may send the open tasks to:
	// "claude", or "off" (the default). otclip writes it once you agree.
	Assistant string `toml:"assistant,omitempty"`
	// AssistantModel is the model to ask, such as "sonnet"; the default is
	// the tool's own.
	AssistantModel string `toml:"assistant_model,omitempty"`
	// AssistantEffort is how much the model thinks: low, medium, high,
	// xhigh or max; the default is the tool's own. The settings screen
	// writes both.
	AssistantEffort string `toml:"assistant_effort,omitempty"`
	// Keys is the shortcuts given other keys, by name: edit = "f5". The
	// settings screen writes them.
	Keys map[string]KeyList `toml:"keys,omitempty"`
}

// Resolved is a loaded, validated configuration ready to use.
type Resolved struct {
	Path            string // the config file that was read (may not exist)
	Server          string
	Token           string
	UpcomingDays    int
	RefreshInterval time.Duration
	QuickAdd        string // auto, server or local
	WeekStart       time.Weekday
	UpdateCheck     bool
	SelfUpdate      bool
	Theme           string // as written; the interface knows the themes
	Accessibility   bool
	Assistant       bool // the user agreed to send their tasks to Claude
	AssistantModel  string
	AssistantEffort string
	// Keys is the shortcuts' keys as written; the interface knows them too.
	Keys     map[string][]string
	Warnings []string
}

// DefaultPath returns $OTCLIP_CONFIG or <user config dir>/otclip/config.toml.
func DefaultPath() (string, error) {
	if p := os.Getenv(EnvConfig); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding your config directory: %w", err)
	}
	return filepath.Join(dir, "otclip", "config.toml"), nil
}

// Read parses the file at path. A missing file is an empty config.
func Read(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if _, err := toml.Decode(string(data), &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Write saves c to path, readable only by the user.
func Write(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# otclip configuration. See https://github.com/jessejcollins/opentodo-cli-plus#configuration\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	// WriteFile keeps the mode of a file that was already there.
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// settingLine matches a top-level line that sets a key, capturing the key.
var settingLine = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+)\s*=`)

// Set writes one setting, a string or a bool, to the config file at path and
// leaves the rest of the file as it is: the other settings, their order and the
// comments. The key's line is replaced where it stands, or added at the end
// (before the first table, if the file has one). A missing file is created,
// readable only by the user.
func Set(path, key string, value any) error {
	if !settingLine.MatchString(key + "=") {
		return fmt.Errorf("%q is not a setting's name", key)
	}
	var line string
	switch v := value.(type) {
	case string:
		line = key + " = " + strconv.Quote(v)
	case bool:
		line = key + " = " + strconv.FormatBool(v)
	default:
		return fmt.Errorf("%s can't be set to %v", key, value)
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	at, table := -1, len(lines)
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			table = i // keys after a table header belong to the table
			break
		}
		if m := settingLine.FindStringSubmatch(l); m != nil && m[1] == key {
			at = i
		}
	}
	switch {
	case at >= 0:
		lines[at] = line
	default:
		lines = append(lines[:table], append([]string{line}, lines[table:]...)...)
	}
	out := strings.Join(lines, "\n") + "\n"
	// The result must still be a config otclip can read.
	var check Config
	if _, err := toml.Decode(out, &check); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(out), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads the config file at path (DefaultPath when empty), applies
// environment overrides and resolves the token.
func Load(path string) (*Resolved, error) {
	if path == "" {
		p, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	c, err := Read(path)
	if err != nil {
		return nil, err
	}
	r := &Resolved{Path: path, Server: c.Server, UpcomingDays: c.UpcomingDays, QuickAdd: c.QuickAdd, Theme: c.Theme, Accessibility: c.Accessibility}
	if len(c.Keys) > 0 {
		r.Keys = make(map[string][]string, len(c.Keys))
		for name, keys := range c.Keys {
			r.Keys[name] = keys
		}
	}
	switch r.QuickAdd {
	case "":
		r.QuickAdd = "auto"
	case "auto", "server", "local":
	default:
		return nil, fmt.Errorf("%s: quick_add must be auto, server or local", path)
	}
	switch strings.ToLower(strings.TrimSpace(c.Assistant)) {
	case "", "off":
	case "claude":
		r.Assistant = true
	default:
		return nil, fmt.Errorf("%s: assistant must be claude or off", path)
	}
	// It becomes an argument of the tool, so it can't look like an option.
	if r.AssistantModel = strings.TrimSpace(c.AssistantModel); strings.HasPrefix(r.AssistantModel, "-") {
		return nil, fmt.Errorf("%s: assistant_model must be a model's name", path)
	}
	switch r.AssistantEffort = strings.ToLower(strings.TrimSpace(c.AssistantEffort)); r.AssistantEffort {
	case "", "low", "medium", "high", "xhigh", "max":
	default:
		return nil, fmt.Errorf("%s: assistant_effort must be low, medium, high, xhigh or max", path)
	}
	r.UpdateCheck = c.UpdateCheck == nil || *c.UpdateCheck
	r.SelfUpdate = c.SelfUpdate == nil || *c.SelfUpdate
	switch strings.ToLower(strings.TrimSpace(c.WeekStart)) {
	case "", "mon", "monday":
		r.WeekStart = time.Monday
	case "sun", "sunday":
		r.WeekStart = time.Sunday
	case "sat", "saturday":
		r.WeekStart = time.Saturday
	default:
		return nil, fmt.Errorf("%s: week_start must be mon, sun or sat", path)
	}
	if v := os.Getenv(EnvServer); v != "" {
		r.Server = v
	}
	if r.Server == "" {
		return nil, &SetupError{fmt.Sprintf("no server configured: run `otclip init`, or set %s", EnvServer)}
	}
	if r.UpcomingDays <= 0 {
		r.UpcomingDays = 14
	}
	r.RefreshInterval = 2 * time.Minute
	if c.RefreshInterval != "" {
		d, err := time.ParseDuration(c.RefreshInterval)
		if c.RefreshInterval == "0" {
			d, err = 0, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: refresh_interval: %w", path, err)
		}
		r.RefreshInterval = d
	}

	switch {
	case os.Getenv(EnvToken) != "":
		r.Token = os.Getenv(EnvToken)
	case c.TokenCommand != "":
		// token_command runs as you: a config file someone else can change
		// would let them run anything as you.
		refuse, warn := othersCanWrite(path)
		if refuse != "" {
			return nil, errors.New(refuse)
		}
		if warn != "" {
			r.Warnings = append(r.Warnings, warn)
		}
		tok, err := runTokenCommand(c.TokenCommand)
		if err != nil {
			return nil, err
		}
		r.Token = tok
	case c.Token != "":
		r.Token = c.Token
		if w := checkPrivate(path); w != "" {
			r.Warnings = append(r.Warnings, w)
		}
	}
	r.Token = strings.TrimSpace(r.Token)
	if r.Token == "" {
		return nil, &SetupError{fmt.Sprintf("no API token: run `otclip init`, set %s, or set token_command in %s", EnvToken, path)}
	}
	return r, nil
}

// SetupError is what Load returns when otclip has no server or no token to
// use: it hasn't been set up, or what it was set up with isn't there (an
// environment variable that this program wasn't started with, say).
type SetupError struct{ msg string }

func (e *SetupError) Error() string { return e.msg }

func runTokenCommand(command string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdin = os.Stdin // lets a password manager prompt
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("token_command failed: %w: %s", err, msg)
		}
		return "", fmt.Errorf("token_command failed: %w", err)
	}
	tok := strings.TrimSpace(string(out))
	if i := strings.IndexByte(tok, '\n'); i >= 0 { // e.g. `pass show` prints extra lines
		tok = strings.TrimSpace(tok[:i])
	}
	if tok == "" {
		return "", errors.New("token_command printed nothing")
	}
	return tok, nil
}

// othersCanWrite checks who else can change the config file or its folder,
// since token_command runs as you. When anyone can (world-writable), refuse
// says why it won't run. When your group can, warn says so: on many systems
// that group is you alone, so it still runs.
func othersCanWrite(path string) (refuse, warn string) {
	if runtime.GOOS == "windows" {
		return "", ""
	}
	for _, p := range []string{path, filepath.Dir(path)} {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		switch perm := fi.Mode().Perm(); {
		case perm&0o002 != 0:
			return fmt.Sprintf("not running token_command: anyone can change %s; run: chmod go-w %q", p, p), ""
		case perm&0o020 != 0 && warn == "":
			warn = fmt.Sprintf("token_command comes from %s, which your group can change; run: chmod g-w %q", p, p)
		}
	}
	return "", warn
}

func checkPrivate(path string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Sprintf("%s holds your API token but is readable by others; run: chmod 600 %q", path, path)
	}
	return ""
}
