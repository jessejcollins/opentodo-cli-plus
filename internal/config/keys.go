package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// KeyList is the keys of one shortcut. The file can hold one key, "f5", or
// several, ["f5", "ctrl+e"]; an empty list turns the shortcut off.
type KeyList []string

// UnmarshalTOML reads one key or a list of them.
func (l *KeyList) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case string:
		*l = KeyList{v}
		return nil
	case []any:
		*l = KeyList{}
		for _, k := range v {
			s, ok := k.(string)
			if !ok {
				return fmt.Errorf("a shortcut's key must be in quotes, not %v", k)
			}
			*l = append(*l, s)
		}
		return nil
	}
	return fmt.Errorf(`a shortcut's keys must be like "f5" or ["f5", "ctrl+e"], not %v`, v)
}

var (
	anyTable  = regexp.MustCompile(`^\s*\[`)
	keysTable = regexp.MustCompile(`^\s*\[\s*keys\s*\]`)
)

// SetKeys writes the keys of one shortcut to the config file's [keys] table
// and leaves the rest of the file as it is, like Set. nil takes the shortcut
// out of the file, which gives it its own keys back.
func SetKeys(path, name string, keys []string) error {
	if !settingLine.MatchString(name + "=") {
		return fmt.Errorf("%q is not a shortcut's name", name)
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	var lines []string
	if text := strings.TrimRight(string(data), "\n"); text != "" {
		lines = strings.Split(text, "\n")
	}

	start := slices.IndexFunc(lines, keysTable.MatchString)
	end := len(lines) // where the [keys] table stops
	at, after := -1, -1
	if start >= 0 {
		for i := start + 1; i < len(lines); i++ {
			if m := settingLine.FindStringSubmatch(lines[i]); m != nil {
				last := entryEnd(lines, i)
				if m[1] == name {
					at, after = i, last
				}
				i = last - 1
			} else if anyTable.MatchString(lines[i]) {
				end = i
				break
			}
		}
		for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
			end-- // a new line goes before the blank ones
		}
	}

	var entry []string
	if keys != nil {
		quoted := make([]string, len(keys))
		for i, k := range keys {
			quoted[i] = strconv.Quote(k)
		}
		value := "[" + strings.Join(quoted, ", ") + "]"
		if len(keys) == 1 {
			value = quoted[0]
		}
		entry = []string{name + " = " + value}
	}
	switch {
	case at >= 0:
		lines = slices.Replace(lines, at, after, entry...)
	case keys == nil:
		return nil // it wasn't there
	case start >= 0:
		lines = slices.Insert(lines, end, entry...)
	default:
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "[keys]", entry[0])
	}

	out := strings.Join(lines, "\n") + "\n"
	// The result must still be a config otclip can read.
	var check Config
	if _, err := toml.Decode(out, &check); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if got, ok := check.Keys[name]; ok != (keys != nil) || !slices.Equal(got, keys) {
		return fmt.Errorf("%s: couldn't change the keys of %s; change it by hand", path, name)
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

// entryEnd is the line after the setting that starts on line i: a list can
// go on over several.
func entryEnd(lines []string, i int) int {
	for end := i + 1; end <= len(lines); end++ {
		var v map[string]any
		if _, err := toml.Decode(strings.Join(lines[i:end], "\n"), &v); err == nil {
			return end
		}
	}
	return i + 1
}
