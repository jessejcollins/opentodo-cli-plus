package e2ee

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// KeyStore is the place on this computer for the account key of one server: a
// file that only the user can read.
type KeyStore struct {
	path   string
	server string
}

// StoredKey is an account key from a KeyStore, with what is known of the key
// record it was unlocked from.
type StoredKey struct {
	Key             []byte
	KeyVersion      int
	RecordCreatedAt int64 // in milliseconds, 0 when the file doesn't say
}

// keyFile is the JSON of the file. Files of earlier versions of otclip have
// this form too, some without record_created_at.
type keyFile struct {
	Server          string `json:"server"`
	KeyVersion      int    `json:"key_version"`
	Key             string `json:"key"`
	CreatedAt       int64  `json:"created_at"`
	RecordCreatedAt int64  `json:"record_created_at,omitempty"`
}

// tempSuffix ends the name of a key file that is still being written.
const tempSuffix = ".tmp"

// NewKeyStore returns the place for server's key under the config folder.
// Nothing is read or made yet.
func NewKeyStore(configDir, server string) KeyStore {
	server = trimServer(server)
	sum := sha256.Sum256([]byte(server))
	return KeyStore{
		path:   filepath.Join(configDir, "keys", hex.EncodeToString(sum[:8])+".json"),
		server: server,
	}
}

// Path returns where the key file is, or would be.
func (s KeyStore) Path() string { return s.path }

// Load returns the stored key, or nil when there is none for this server. It
// refuses a file that other users of the computer have access to.
func (s KeyStore) Load() (*StoredKey, error) {
	f, err := os.Open(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// On Windows the mode says nothing about who has access.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s is readable by others; run: chmod 600 %q", s.path, s.path)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	// The reason stays out of these messages, because it can quote the file.
	damaged := fmt.Errorf("the key file %s is damaged; run `otclip lock` and then `otclip unlock`", s.path)
	var kf keyFile
	if err := json.Unmarshal(data, &kf); err != nil {
		return nil, damaged
	}
	key, err := b64.DecodeString(kf.Key)
	if err != nil || len(key) != KeySize {
		return nil, damaged
	}
	if trimServer(kf.Server) != s.server {
		return nil, nil // copied from another server's
	}
	return &StoredKey{Key: key, KeyVersion: kf.KeyVersion, RecordCreatedAt: kf.RecordCreatedAt}, nil
}

// Save stores the account key that was unlocked from rec, in place of the one
// stored before.
func (s KeyStore) Save(rec KeyRecord, key []byte) error {
	if err := checkKeySize(key); err != nil {
		return err
	}
	data, err := json.MarshalIndent(keyFile{
		Server:          s.server,
		KeyVersion:      rec.Version,
		Key:             b64.EncodeToString(key),
		CreatedAt:       time.Now().UnixMilli(),
		RecordCreatedAt: rec.CreatedAt,
	}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// MkdirAll keeps the mode of a folder that was already there.
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	return replaceFile(s.path, append(data, '\n'))
}

// replaceFile writes a file that only the user can read. The file at path is
// the old one or the complete new one at any moment, whatever interrupts it.
func replaceFile(path string, data []byte) error {
	// CreateTemp makes the file with mode 0600.
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*"+tempSuffix)
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Sync(), tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Remove deletes the stored key, and what an interrupted Save left of one. It
// is fine when there is none.
func (s KeyStore) Remove() error {
	dir, name := filepath.Split(s.path)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		unfinished := strings.HasPrefix(e.Name(), name+".") && strings.HasSuffix(e.Name(), tempSuffix)
		if e.Name() != name && !unfinished {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// NewerThan reports whether the key came from a newer key record than rec. A
// server that offers such a rec was restored from an old backup, or is trying
// to bring back a passphrase that the user has replaced.
func (k StoredKey) NewerThan(rec KeyRecord) bool {
	if k.RecordCreatedAt == 0 {
		return false // the file doesn't say how old the record was
	}
	if k.RecordCreatedAt != rec.CreatedAt {
		return k.RecordCreatedAt > rec.CreatedAt
	}
	return k.KeyVersion > rec.Version
}

func trimServer(server string) string { return strings.TrimRight(server, "/") }
