package e2ee

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// KeyFile is an unlocked account key kept on this machine, in an owner-only
// file next to the configuration (like `ot encryption unlock` does).
type KeyFile struct {
	Server          string `json:"server"`
	KeyVersion      int    `json:"key_version"`
	Key             string `json:"key"` // base64url, 32 bytes; never printed
	CreatedAt       int64  `json:"created_at"`
	RecordCreatedAt int64  `json:"record_created_at,omitempty"`
}

// KeyPath is where the key for server is stored, under configDir/keys.
func KeyPath(configDir, server string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(server, "/")))
	return filepath.Join(configDir, "keys", hex.EncodeToString(sum[:8])+".json")
}

// SaveKey stores key for server, readable only by the user.
func SaveKey(path, server string, rec KeyRecord, key []byte) error {
	kf := KeyFile{
		Server:          strings.TrimRight(server, "/"),
		KeyVersion:      rec.Version,
		Key:             b64.EncodeToString(key),
		CreatedAt:       time.Now().UnixMilli(),
		RecordCreatedAt: rec.CreatedAt,
	}
	data, err := json.MarshalIndent(kf, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadKey reads the stored key. It returns (nil, nil, nil) when there is none.
func LoadKey(path string) (*KeyFile, []byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 {
			return nil, nil, fmt.Errorf("%s holds your encryption key but is readable by others; run: chmod 600 %q", path, path)
		}
	}
	var kf KeyFile
	if err := json.Unmarshal(data, &kf); err != nil {
		return nil, nil, fmt.Errorf("the stored encryption key is unreadable; run `otclip lock` then `otclip unlock`")
	}
	key, err := b64.DecodeString(kf.Key)
	if err != nil || len(key) != KeySize {
		return nil, nil, fmt.Errorf("the stored encryption key is unreadable; run `otclip lock` then `otclip unlock`")
	}
	return &kf, key, nil
}

// RemoveKey deletes the stored key. A missing file is not an error.
func RemoveKey(path string) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
