package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/config"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	focus "github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// session is the account, connected and ready to read and write: what the
// task list and the commands that work on tasks start from.
type session struct {
	cfg *config.Resolved
	st  *store.Store
	// focus is the focus session that the user's devices share.
	focus *focus.Session
	// warnings are for the user to see, where the caller can show them.
	warnings []string
}

// serverQuickAdd reports whether a new task's line goes to the server's
// parser, which reads more than the built-in one. On an encrypted account
// it stays on this machine unless the config says otherwise.
func (s *session) serverQuickAdd() bool {
	return s.cfg.QuickAdd == "server" || (s.cfg.QuickAdd == "auto" && !s.st.Encrypted())
}

// openSession loads the config, checks the token and gets the account's
// encryption key: the one stored by `otclip unlock`, or on a terminal by
// asking for the passphrase.
func openSession(cfgPath string) (*session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	cfg, c, me, err := connect(ctx, cfgPath)
	cancel()
	if err != nil {
		return nil, err
	}
	s := &session{cfg: cfg}
	var key []byte
	if me.Encryption.Enabled {
		kf, k, err := e2ee.LoadKey(keyPath(cfg))
		if err != nil {
			return nil, err
		}
		if k == nil || strings.TrimRight(kf.Server, "/") != strings.TrimRight(cfg.Server, "/") {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return nil, errors.New("this account uses end-to-end encryption: run `otclip unlock` first")
			}
			fmt.Println("This account uses end-to-end encryption. Unlock it on this machine to read your tasks.")
			if k, err = unlock(cfg, c, false); err != nil {
				return nil, err
			}
		} else if kf.KeyVersion != me.Encryption.KeyVersion {
			s.warnings = append(s.warnings, "your encryption key record changed since you unlocked; run `otclip unlock` if titles don't decrypt")
		}
		key = k
	}
	if s.st, err = store.New(c, me, key); err != nil {
		return nil, err
	}
	// This installation's device id and clock, for the writes that go through
	// sync (today's focus and the focus timer).
	device := pushsync.Path(filepath.Dir(cfg.Path), cfg.Server)
	if s.st.Device, err = pushsync.Open(c, device, cfg.Server); err != nil {
		return nil, err
	}
	if s.focus, err = focus.Open(c, s.st.Device, device, cfg.Server, me.User.ID); err != nil {
		return nil, err
	}
	if api.Insecure(cfg.Server) {
		s.warnings = append(s.warnings, insecureWarning(cfg.Server))
	}
	if cfg.QuickAdd == "server" && s.st.Encrypted() {
		s.warnings = append(s.warnings, "quick_add = \"server\" sends new task titles to the server's parser in plaintext")
	}
	return s, nil
}
