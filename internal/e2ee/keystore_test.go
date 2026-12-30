package e2ee

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	testServer = "https://todo.example.com"
	testKeyB64 = "Aa7LmIlGNjPJJw20sH7ToPq9IkNLv9vkAOTNpIjU-BQ"
)

var testKeyRecord = KeyRecord{Version: 3, CreatedAt: 1798000000000}

// savedStore is a store in a new folder with testKey in it.
func savedStore(t *testing.T) KeyStore {
	t.Helper()
	s := NewKeyStore(t.TempDir(), testServer)
	if err := s.Save(testKeyRecord, testKey); err != nil {
		t.Fatal(err)
	}
	return s
}

// writeKeyFile puts a file made by hand where s looks for one.
func writeKeyFile(t *testing.T, s KeyStore, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.Path(), mode); err != nil {
		t.Fatal(err)
	}
}

func TestKeyStorePath(t *testing.T) {
	want := filepath.Join("conf", "keys", "b26cf76684f70e46.json")
	for _, server := range []string{testServer, testServer + "/", testServer + "//"} {
		if got := NewKeyStore("conf", server).Path(); got != want {
			t.Errorf("path for %s = %s, want %s", server, got, want)
		}
	}
	if NewKeyStore("conf", "https://other.example.com").Path() == want {
		t.Error("two servers share a file")
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	if err := NewKeyStore(dir, testServer+"/").Save(testKeyRecord, testKey); err != nil {
		t.Fatal(err)
	}
	got, err := NewKeyStore(dir, testServer).Load()
	if err != nil || got == nil {
		t.Fatalf("Load = %v, %v", got, err)
	}
	if !bytes.Equal(got.Key, testKey) || got.KeyVersion != 3 || got.RecordCreatedAt != 1798000000000 {
		t.Errorf("Load = %+v", got)
	}
}

// Earlier and later versions of otclip read this file too.
func TestSaveFormat(t *testing.T) {
	s := NewKeyStore(t.TempDir(), testServer+"/")
	for _, c := range []struct {
		rec  KeyRecord
		last string
	}{
		{testKeyRecord, ",\n  \"record_created_at\": 1798000000000\n}\n"},
		{KeyRecord{Version: 3}, "\n}\n"},
	} {
		before := time.Now().UnixMilli()
		if err := s.Save(c.rec, testKey); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(s.Path())
		if err != nil {
			t.Fatal(err)
		}
		var times struct {
			CreatedAt int64 `json:"created_at"`
		}
		if err := json.Unmarshal(data, &times); err != nil {
			t.Fatal(err)
		}
		if times.CreatedAt < before || times.CreatedAt > time.Now().UnixMilli() {
			t.Errorf("created_at = %d, want now", times.CreatedAt)
		}
		want := fmt.Sprintf("{\n  \"server\": %q,\n  \"key_version\": 3,\n  \"key\": %q,\n  \"created_at\": %d%s",
			testServer, testKeyB64, times.CreatedAt, c.last)
		if string(data) != want {
			t.Errorf("the file is\n%s\nwant\n%s", data, want)
		}
	}
}

func TestLoadOlderFile(t *testing.T) {
	s := NewKeyStore(t.TempDir(), testServer)
	writeKeyFile(t, s, `{"server":"https://todo.example.com","key_version":1,"key":"`+testKeyB64+`","created_at":1798502400000}`, 0o600)
	got, err := s.Load()
	if err != nil || got == nil {
		t.Fatalf("Load = %v, %v", got, err)
	}
	if !bytes.Equal(got.Key, testKey) || got.KeyVersion != 1 || got.RecordCreatedAt != 0 {
		t.Errorf("Load = %+v", got)
	}
}

func TestLoadNoKey(t *testing.T) {
	s := NewKeyStore(t.TempDir(), testServer)
	if got, err := s.Load(); got != nil || err != nil {
		t.Errorf("no folder: Load = %v, %v", got, err)
	}
	if err := os.Mkdir(filepath.Dir(s.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Load(); got != nil || err != nil {
		t.Errorf("no file: Load = %v, %v", got, err)
	}
	writeKeyFile(t, s, `{"server":"https://other.example.com","key_version":1,"key":"`+testKeyB64+`"}`, 0o600)
	if got, err := s.Load(); got != nil || err != nil {
		t.Errorf("another server's file: Load = %v, %v", got, err)
	}
}

func TestSavePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	s := NewKeyStore(t.TempDir(), testServer)
	dir := filepath.Dir(s.Path())
	check := func(when string) {
		t.Helper()
		for path, want := range map[string]fs.FileMode{dir: 0o700, s.Path(): 0o600} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != want {
				t.Errorf("%s: %s has mode %o, want %o", when, path, got, want)
			}
		}
	}
	if err := s.Save(testKeyRecord, testKey); err != nil {
		t.Fatal(err)
	}
	check("new")
	for path, mode := range map[string]fs.FileMode{dir: 0o755, s.Path(): 0o644} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save(testKeyRecord, testKey); err != nil {
		t.Fatal(err)
	}
	check("replacing one that others could read")
}

func TestLoadRefusesSharedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	s := savedStore(t)
	for _, mode := range []fs.FileMode{0o640, 0o604, 0o620, 0o602, 0o610, 0o601, 0o644, 0o666} {
		if err := os.Chmod(s.Path(), mode); err != nil {
			t.Fatal(err)
		}
		got, err := s.Load()
		if err == nil || got != nil {
			t.Errorf("mode %o: Load = %v, %v, want a refusal", mode, got, err)
		} else if want := s.Path() + " is readable by others; run: chmod 600 "; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("mode %o: %q, want %q…", mode, err, want)
		}
	}
	for _, mode := range []fs.FileMode{0o600, 0o400} {
		if err := os.Chmod(s.Path(), mode); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Load(); err != nil || got == nil {
			t.Errorf("mode %o: Load = %v, %v", mode, got, err)
		}
	}
}

func TestLoadRefusesDamagedFile(t *testing.T) {
	s := NewKeyStore(t.TempDir(), testServer)
	for what, content := range map[string]string{
		"empty":            ``,
		"cut short":        `{"server":"https://todo.example.com","key_version":1,"key":"` + testKeyB64,
		"not JSON":         testKeyB64,
		"no key":           `{"server":"https://todo.example.com","key_version":1}`,
		"key too short":    `{"server":"https://todo.example.com","key":"` + testKeyB64[:22] + `"}`,
		"key too long":     `{"server":"https://todo.example.com","key":"` + testKeyB64 + `AAAA"}`,
		"key not base64":   `{"server":"https://todo.example.com","key":"` + testKeyB64[:42] + `!"}`,
		"key not text":     `{"server":"https://todo.example.com","key":[1,2,3]}`,
		"key somewhere":    `{"server":"https://todo.example.com","key_version":"` + testKeyB64 + `"}`,
		"something behind": `{"server":"https://todo.example.com","key":"` + testKeyB64 + `"} x`,
	} {
		writeKeyFile(t, s, content, 0o600)
		got, err := s.Load()
		if err == nil || got != nil {
			t.Errorf("%s: Load = %v, %v, want a refusal", what, got, err)
			continue
		}
		msg := err.Error()
		lock, unlock := strings.Index(msg, "`otclip lock`"), strings.Index(msg, "`otclip unlock`")
		if lock < 0 || unlock < lock {
			t.Errorf("%s: %q doesn't say how to repair it", what, msg)
		}
		if strings.Contains(msg, testKeyB64[:8]) {
			t.Errorf("%s: the message holds the key", what)
		}
	}
}

func TestSaveRefusesOtherKeySizes(t *testing.T) {
	s := savedStore(t)
	if err := s.Save(testKeyRecord, testKey[:16]); err == nil {
		t.Error("saved a key of 16 bytes")
	}
	if got, err := s.Load(); err != nil || got == nil || !bytes.Equal(got.Key, testKey) {
		t.Errorf("the old key is gone: %v, %v", got, err)
	}
}

func TestSaveReplacesAndLeavesNothingElse(t *testing.T) {
	s := savedStore(t)
	other := bytes.Repeat([]byte{9}, KeySize)
	if err := s.Save(KeyRecord{Version: 4}, other); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Load(); err != nil || got == nil || !bytes.Equal(got.Key, other) || got.KeyVersion != 4 {
		t.Errorf("Load = %v, %v, want the new key", got, err)
	}
	if names := filesIn(t, filepath.Dir(s.Path())); len(names) != 1 {
		t.Errorf("the folder holds %v", names)
	}
}

func TestFailedSaveLeavesNothing(t *testing.T) {
	s := NewKeyStore(t.TempDir(), testServer)
	// A folder in the file's place can't be replaced by a file.
	if err := os.MkdirAll(filepath.Join(s.Path(), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(testKeyRecord, testKey); err == nil {
		t.Error("Save reported no error")
	}
	if names := filesIn(t, filepath.Dir(s.Path())); len(names) != 1 {
		t.Errorf("the folder holds %v", names)
	}
}

func TestRemove(t *testing.T) {
	s := savedStore(t)
	dir := filepath.Dir(s.Path())
	other := NewKeyStore(filepath.Dir(dir), "https://other.example.com")
	if err := other.Save(testKeyRecord, testKey); err != nil {
		t.Fatal(err)
	}
	// What a Save that was killed halfway leaves behind.
	if err := os.WriteFile(s.Path()+".123.tmp", []byte(testKeyB64), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Load(); got != nil || err != nil {
		t.Errorf("after Remove, Load = %v, %v", got, err)
	}
	if names := filesIn(t, dir); len(names) != 1 || names[0] != filepath.Base(other.Path()) {
		t.Errorf("the folder holds %v, want only the other server's key", names)
	}
	if err := s.Remove(); err != nil {
		t.Errorf("removing no file: %v", err)
	}
	if err := NewKeyStore(t.TempDir(), testServer).Remove(); err != nil {
		t.Errorf("removing without a folder: %v", err)
	}
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestNewerThan(t *testing.T) {
	for _, c := range []struct {
		what   string
		stored StoredKey
		rec    KeyRecord
		want   bool
	}{
		{"the same record", StoredKey{KeyVersion: 2, RecordCreatedAt: 100}, KeyRecord{Version: 2, CreatedAt: 100}, false},
		{"a later version", StoredKey{KeyVersion: 2, RecordCreatedAt: 100}, KeyRecord{Version: 3, CreatedAt: 100}, false},
		{"an earlier version", StoredKey{KeyVersion: 2, RecordCreatedAt: 100}, KeyRecord{Version: 1, CreatedAt: 100}, true},
		{"created later, versions start again", StoredKey{KeyVersion: 5, RecordCreatedAt: 100}, KeyRecord{Version: 1, CreatedAt: 101}, false},
		{"created earlier", StoredKey{KeyVersion: 1, RecordCreatedAt: 100}, KeyRecord{Version: 9, CreatedAt: 99}, true},
		{"a record without a time", StoredKey{KeyVersion: 1, RecordCreatedAt: 100}, KeyRecord{Version: 1}, true},
		{"a file without a time", StoredKey{KeyVersion: 5}, KeyRecord{Version: 1, CreatedAt: 1}, false},
		{"neither has a time", StoredKey{KeyVersion: 5}, KeyRecord{Version: 1}, false},
	} {
		if got := c.stored.NewerThan(c.rec); got != c.want {
			t.Errorf("%s: NewerThan = %v, want %v", c.what, got, c.want)
		}
	}
}
