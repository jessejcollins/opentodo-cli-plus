// Command otclip is a keyboard-driven terminal client for OpenTodo.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
	"github.com/jessejcollins/opentodo-cli-plus/internal/config"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
	"github.com/jessejcollins/opentodo-cli-plus/internal/tui"
	"github.com/jessejcollins/opentodo-cli-plus/internal/update"
)

// effectTime is how long a changed task's row shows the change (a
// completion, a deletion) before it goes where it now belongs; a move shows
// its chevrons for 5/3 of it, three steps of a quarter of a second.
const effectTime = 450 * time.Millisecond

const usage = `otclip: a keyboard-driven terminal client for OpenTodo

Usage:
  otclip [--config FILE]       open your tasks, on Today
  otclip add TASK…             add a task without opening otclip (see otclip add --help)
  otclip today                 print today's tasks and end (also: inbox, upcoming; --json)
  otclip init                  set the server and API token
  otclip unlock [--recovery]   unlock an end-to-end encrypted account on this machine
  otclip lock                  forget the stored encryption key
  otclip status                show the connection and encryption state
  otclip demo                  try otclip on a made-up account (see otclip demo --help)
  otclip update [--yes]        install the newest release, if there is one
  otclip version

Environment:
  OPENTODO_SERVER   server address (overrides the config file)
  OPENTODO_TOKEN    API token (overrides token and token_command)
  OTCLIP_CONFIG     config file path

Press ? inside otclip for the keys.
`

func main() {
	// Started from Windows Explorer (a double-click, a shortcut), otclip has
	// a console window of its own, which closes the moment otclip ends.
	alone := ownsConsole()
	if runtime.GOOS == "windows" {
		if exe, err := update.Executable(); err == nil {
			update.CleanUp(exe) // the program an update moved aside
		}
	}
	cmd, code := run(os.Args[1:], alone)
	if pauseBeforeExit(alone, cmd, code) {
		waitForEnter()
	}
	os.Exit(code)
}

// pauseBeforeExit reports whether to wait for Enter before ending, so that
// what was printed can be read before the window closes: an error, or the
// output of a command. Leaving the task list needs no pause.
func pauseBeforeExit(alone bool, cmd string, code int) bool {
	return alone && (code != 0 || cmd != "")
}

func waitForEnter() {
	fmt.Fprint(os.Stderr, "\nPress Enter to close this window. ")
	_, _ = stdin.ReadString('\n')
}

// run runs the command line and returns the command's name ("" for the task
// list) and the exit code. alone says otclip has its console to itself.
func run(argv []string, alone bool) (string, int) {
	fs := flag.NewFlagSet("otclip", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "config file (default: "+defaultPathHint()+")")
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "help", 0
		}
		return "", 2
	}
	args := fs.Args()
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "":
		err = runTUI(*cfgPath)
		// Nobody can type `otclip init` into a window that is about to
		// close: offer the setup here.
		var setup *config.SetupError
		if alone && errors.As(err, &setup) {
			err = firstRun(*cfgPath, setup)
		}
	case "add":
		err = runAdd(*cfgPath, args)
	case "today", "inbox", "upcoming":
		err = runList(*cfgPath, cmd, args)
	case "init":
		err = runInit(*cfgPath)
	case "unlock":
		recovery := len(args) > 0 && (args[0] == "--recovery" || args[0] == "-recovery")
		err = runUnlock(*cfgPath, recovery)
	case "lock":
		err = runLock(*cfgPath)
	case "status":
		err = runStatus(*cfgPath)
	case "demo":
		err = runDemo(args)
	case "update":
		err = runUpdate(args)
	case "version", "--version":
		fmt.Println("otclip", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "otclip: unknown command %q\n\n%s", cmd, usage)
		return cmd, 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "otclip:", err)
		return cmd, 1
	}
	return cmd, 0
}

// firstRun is the task list started in a window of its own before otclip
// can connect: it says why, offers the setup, and then opens the list.
func firstRun(cfgPath string, why error) error {
	fmt.Printf("otclip can't start yet: %v\n\n", why)
	if a := strings.ToLower(prompt(stdin, "Set it up now? (y/n)", "y", "")); a != "y" && a != "yes" {
		return errors.New("not set up")
	}
	fmt.Println()
	ready, err := setup(cfgPath)
	if err != nil || !ready {
		return err
	}
	return runTUI(cfgPath)
}

func defaultPathHint() string {
	if p, err := config.DefaultPath(); err == nil {
		return p
	}
	return "<config dir>/otclip/config.toml"
}

// updateCheck is the startup check for a newer release, or nil when the
// config turns it off.
func updateCheck(cfg *config.Resolved) func(context.Context) (string, error) {
	if !cfg.UpdateCheck {
		return nil
	}
	return func(ctx context.Context) (string, error) {
		return update.Checker{UserAgent: userAgent()}.Newer(ctx, version)
	}
}

func userAgent() string {
	return "otclip/" + version + " (+https://github.com/jessejcollins/opentodo-cli-plus)"
}

// connect loads the config, checks the token and returns the client and account.
func connect(ctx context.Context, cfgPath string) (*config.Resolved, *api.Client, *api.Me, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, w := range cfg.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	c, err := api.New(cfg.Server, cfg.Token, userAgent())
	if err != nil {
		return nil, nil, nil, err
	}
	me, err := c.Me(ctx)
	if err != nil {
		if api.IsUnauthorized(err) {
			return nil, nil, nil, fmt.Errorf("%s rejected the API token: create a new one in Settings → Integrations → API tokens, then run `otclip init`", cfg.Server)
		}
		return nil, nil, nil, fmt.Errorf("connecting to %s: %w", cfg.Server, err)
	}
	return cfg, c, me, nil
}

// keyStore is where the account key of the configured server is kept.
func keyStore(cfg *config.Resolved) e2ee.KeyStore {
	return e2ee.NewKeyStore(filepath.Dir(cfg.Path), cfg.Server)
}

func runTUI(cfgPath string) error {
	s, err := openSession(cfgPath)
	if err != nil {
		return err
	}
	cfg, st, warnings := s.cfg, s.st, s.warnings
	host := cfg.Server
	if u, err := url.Parse(cfg.Server); err == nil && u.Host != "" {
		host = u.Host
	}
	m := tui.New(tui.Options{
		Store:           st,
		Session:         s.focus,
		ServerHost:      host,
		UpcomingDays:    cfg.UpcomingDays,
		RefreshInterval: cfg.RefreshInterval,
		ServerQuickAdd:  s.serverQuickAdd(),
		Warnings:        warnings,
		Version:         version,
		WeekStart:       cfg.WeekStart,
		CheckUpdate:     updateCheck(cfg),
		UpdateURL:       update.DownloadURL,
		OfferUpdate:     canSelfUpdate(),
		NoSelfUpdate:    !cfg.SelfUpdate,
		Theme:           cfg.Theme,
		Accessibility:   cfg.Accessibility,
		SaveSetting:     func(key string, value any) error { return config.Set(cfg.Path, key, value) },
		Keys:            cfg.Keys,
		SaveKeys:        func(name string, keys []string) error { return config.SetKeys(cfg.Path, name, keys) },
		EffectTime:      effectTime,
		Assistant:       assist.Claude{},
		AssistantModel:  cfg.AssistantModel,
		AssistantEffort: cfg.AssistantEffort,
		AssistantOn:     cfg.Assistant,
	})
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		return err
	}
	if fm, ok := final.(tui.Model); ok && fm.UpdateTo() != "" {
		return updateAndRestart(fm.UpdateTo())
	}
	return nil
}

func runInit(cfgPath string) error {
	ready, err := setup(cfgPath)
	if err == nil && ready {
		fmt.Println("\nAll set. Run `otclip` to start.")
	}
	return err
}

// setup asks for the server and the token, saves them, checks the connection
// and unlocks encryption. ready is false when the token is still to come,
// from an environment variable that isn't set yet.
func setup(cfgPath string) (ready bool, err error) {
	if cfgPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return false, err
		}
		cfgPath = p
	}
	cur, err := config.Read(cfgPath)
	if err != nil {
		return false, err
	}
	in := stdin
	fmt.Printf("Configuring otclip (%s)\n\n", cfgPath)

	server := prompt(in, "OpenTodo server address", cur.Server, "https://todo.example.com")
	if server == "" {
		return false, errors.New("a server address is required")
	}
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	server = strings.TrimRight(server, "/")
	if _, err := api.New(server, "", ""); err != nil {
		return false, err
	}
	if api.Insecure(server) {
		fmt.Println("warning: " + insecureWarning(server))
	}

	fmt.Println(`
otclip needs an API token. Create one in OpenTodo under
Settings → Integrations → API tokens (access level "Full").

Where should otclip read it from?
  1) store it in the config file (readable only by you)
  2) a command that prints it, e.g. ` + "`pass show opentodo`" + ` or ` + "`op read op://…`" + `
  3) the OPENTODO_TOKEN environment variable (nothing is stored)`)
	choice := prompt(in, "Choose", "1", "")
	next := cur
	next.Server = server
	var token string
	switch choice {
	case "1":
		token, err = readSecret("API token (input hidden): ")
		if err != nil {
			return false, err
		}
		token = strings.TrimSpace(token)
		next.Token, next.TokenCommand = token, ""
	case "2":
		next.TokenCommand = prompt(in, "Command", cur.TokenCommand, "")
		next.Token = ""
		if next.TokenCommand == "" {
			return false, errors.New("a token command is required")
		}
	case "3":
		next.Token, next.TokenCommand = "", ""
		token = os.Getenv(config.EnvToken)
		if token == "" {
			fmt.Println("\nSet OPENTODO_TOKEN in your shell profile, then run `otclip status` to check it.")
		}
	default:
		return false, fmt.Errorf("unknown choice %q", choice)
	}
	if err := config.Write(cfgPath, next); err != nil {
		return false, err
	}
	fmt.Printf("\nSaved %s\n", cfgPath)

	if choice == "3" && token == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, c, me, err := connect(ctx, cfgPath)
	if err != nil {
		return false, err
	}
	fmt.Printf("Connected to %s as %s (token scope: %s).\n", cfg.Server, displayName(me), me.Auth.Scope)
	if me.Auth.Scope == "read" {
		fmt.Println("warning: a read-only token can list tasks but not change them.")
	}
	if me.Encryption.Enabled {
		fmt.Println("\nThis account uses end-to-end encryption.")
		if _, err := unlock(cfg, c, false); err != nil {
			return false, err
		}
	}
	return true, nil
}

func runUnlock(cfgPath string, recovery bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, c, me, err := connect(ctx, cfgPath)
	if err != nil {
		return err
	}
	if !me.Encryption.Enabled {
		return errors.New("this account doesn't use end-to-end encryption, so there is nothing to unlock")
	}
	_, err = unlock(cfg, c, recovery)
	return err
}

// unlock fetches the key record, asks for the passphrase (or recovery key),
// unwraps the account key and stores it in an owner-only file.
func unlock(cfg *config.Resolved, c *api.Client, recovery bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var rec e2ee.KeyRecord
	ok, err := c.KeyRecord(ctx, &rec)
	if err != nil {
		return nil, fmt.Errorf("reading the encryption key record: %w", err)
	}
	if !ok {
		return nil, errors.New("the server has no encryption key record for this account")
	}
	keys := keyStore(cfg)
	stored, err := keys.Load()
	if err != nil {
		return nil, err
	}
	if stored != nil && stored.NewerThan(rec) {
		return nil, errors.New("the server sent an older encryption key record than the one your stored key came from: it may have been restored from an old backup, or tampered with. Your stored key was kept; ask the server's operator to check the server")
	}
	for attempt := 1; attempt <= 3; attempt++ {
		var key []byte
		if recovery {
			secret, err := readSecret("Recovery key: ")
			if err != nil {
				return nil, err
			}
			key, err = rec.Recover(secret)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
		} else {
			secret, err := readSecret("Encryption passphrase (input hidden): ")
			if err != nil {
				return nil, err
			}
			fmt.Print("Unlocking… ")
			key, err = rec.Unlock(secret)
			fmt.Println()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				if !errors.Is(err, e2ee.ErrWrongSecret) {
					return nil, err
				}
				continue
			}
		}
		if err := keys.Save(rec, key); err != nil {
			return nil, fmt.Errorf("storing the key: %w", err)
		}
		fmt.Printf("Unlocked. The account key is stored in %s (readable only by you).\nRun `otclip lock` to remove it.\n", keys.Path())
		return key, nil
	}
	return nil, errors.New("not unlocked")
}

func runLock(cfgPath string) error {
	if cfgPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		cfgPath = p
	}
	c, err := config.Read(cfgPath)
	if err != nil {
		return err
	}
	server := c.Server
	if v := os.Getenv(config.EnvServer); v != "" {
		server = v
	}
	if server == "" {
		return errors.New("no server configured")
	}
	if err := e2ee.NewKeyStore(filepath.Dir(cfgPath), server).Remove(); err != nil {
		return err
	}
	fmt.Println("Locked: the stored encryption key was removed.")
	return nil
}

func runStatus(cfgPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, _, me, err := connect(ctx, cfgPath)
	if err != nil {
		return err
	}
	fmt.Printf("config:     %s\n", cfg.Path)
	fmt.Printf("server:     %s\n", cfg.Server)
	if api.Insecure(cfg.Server) {
		fmt.Printf("warning:    %s\n", insecureWarning(cfg.Server))
	}
	fmt.Printf("account:    %s\n", displayName(me))
	fmt.Printf("token:      %s scope\n", me.Auth.Scope)
	state := "off"
	if me.Encryption.Enabled {
		stored, err := keyStore(cfg).Load()
		switch {
		case err != nil:
			state = "on, key file problem: " + err.Error()
		case stored == nil:
			state = "on, locked (run `otclip unlock`)"
		case stored.KeyVersion != me.Encryption.KeyVersion:
			state = "on, stale key (run `otclip unlock`)"
		default:
			state = "on, unlocked"
		}
	}
	fmt.Printf("encryption: %s\n", state)
	v := version
	if check := updateCheck(cfg); check == nil {
		v += " (update check is off)"
	} else if newer, err := check(ctx); err == nil && newer != "" {
		v += " (" + newer + " is available: " + update.DownloadURL + ")"
	} else if err == nil {
		v += " (up to date)"
	}
	fmt.Printf("version:    %s\n", v)
	return nil
}

func displayName(me *api.Me) string {
	if me.User.Name != "" {
		return safetext.Line(me.User.Name)
	}
	return safetext.Line(me.User.Email)
}

// insecureWarning is what to say when the server is plain http to another
// computer: the API token crosses the network unencrypted.
func insecureWarning(server string) string {
	return server + " is plain http: your API token is sent unencrypted. Use https:// unless the server is on this computer"
}

// stdin is the one reader of the standard input. Every question reads from
// it: a second reader would lose what the first had already buffered, such
// as the token after the server's address when the answers are piped in.
var stdin = bufio.NewReader(os.Stdin)

func prompt(in *bufio.Reader, label, def, example string) string {
	switch {
	case def != "":
		fmt.Printf("%s [%s]: ", label, def)
	case example != "":
		fmt.Printf("%s (e.g. %s): ", label, example)
	default:
		fmt.Printf("%s: ", label)
	}
	s, _ := in.ReadString('\n')
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	return s
}

func readSecret(label string) (string, error) {
	fmt.Print(label)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		s, err := stdin.ReadString('\n')
		if err != nil && s == "" {
			return "", err
		}
		return strings.TrimRight(s, "\r\n"), nil
	}
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", err
	}
	return string(b), nil // a passphrase may begin or end with spaces
}
