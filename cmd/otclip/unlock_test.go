package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/config"
	"github.com/jessejcollins/opentodo-cli-plus/internal/e2ee"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

// configFor writes a config file for a fake server in a new folder.
func configFor(t *testing.T, srv *fakeserver.Server) *config.Resolved {
	t.Helper()
	t.Setenv(config.EnvServer, "")
	t.Setenv(config.EnvToken, "")
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Write(path, config.Config{Server: srv.URL, Token: fakeserver.Token}); err != nil {
		t.Fatal(err)
	}
	return &config.Resolved{Path: path, Server: srv.URL}
}

func TestUnlockWithoutEncryption(t *testing.T) {
	srv, _ := fakeStore(t, false)
	err := runUnlock(configFor(t, srv).Path, false)
	if err == nil || !strings.Contains(err.Error(), "nothing to unlock") {
		t.Errorf("runUnlock = %v", err)
	}
}

// A server that offers an older key record than before was restored from a
// backup or isn't honest: the key at hand stays, and nothing is asked.
func TestUnlockRefusesOlderRecord(t *testing.T) {
	srv, _ := fakeStore(t, true)
	cfg := configFor(t, srv)
	c, err := api.New(srv.URL, fakeserver.Token, "test")
	if err != nil {
		t.Fatal(err)
	}
	// The fake server's record is version 1, created at 1.
	for _, rec := range []e2ee.KeyRecord{{Version: 1, CreatedAt: 2}, {Version: 2, CreatedAt: 1}} {
		if err := keyStore(cfg).Save(rec, srv.Key()); err != nil {
			t.Fatal(err)
		}
		for _, recovery := range []bool{false, true} {
			key, err := unlock(cfg, c, recovery)
			if err == nil || key != nil || !strings.Contains(err.Error(), "stored key was kept") || !strings.Contains(err.Error(), "operator") {
				t.Errorf("unlock over %+v = %x, %v", rec, key, err)
			}
		}
		stored, err := keyStore(cfg).Load()
		if err != nil || stored == nil || !bytes.Equal(stored.Key, srv.Key()) || stored.KeyVersion != rec.Version {
			t.Errorf("the stored key is now %v, %v", stored, err)
		}
	}
}

func TestSessionUsesStoredKeyUntilLock(t *testing.T) {
	srv, _ := fakeStore(t, true)
	cfg := configFor(t, srv)
	for _, c := range []struct{ version, warnings int }{{1, 0}, {2, 1}} {
		if err := keyStore(cfg).Save(e2ee.KeyRecord{Version: c.version, CreatedAt: 1}, srv.Key()); err != nil {
			t.Fatal(err)
		}
		s, err := openSession(cfg.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !s.st.Encrypted() || len(s.warnings) != c.warnings {
			t.Errorf("key version %d: encrypted %v, warnings %q", c.version, s.st.Encrypted(), s.warnings)
		}
	}
	if err := runLock(cfg.Path); err != nil {
		t.Fatal(err)
	}
	if stored, err := keyStore(cfg).Load(); stored != nil || err != nil {
		t.Errorf("after runLock: %v, %v", stored, err)
	}
}
