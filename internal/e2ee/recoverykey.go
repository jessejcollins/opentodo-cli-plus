package e2ee

import (
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"strings"
)

const (
	recoveryKeySize    = 32
	recoveryKeyChars   = 52 // the key itself, in base32
	recoveryCheckChars = 4  // the checksum after it
)

// ErrRecoveryKeyTypo is what Recover returns for text that can't be anyone's
// recovery key.
var ErrRecoveryKeyTypo = errors.New("this recovery key has a typo: it is 14 groups of 4 letters and digits; compare it with your copy and type it again")

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// parseRecoveryKey reads a recovery key as people type it: in any case, with
// or without the dashes, and with the digits that look like a letter.
func parseRecoveryKey(typed string) ([]byte, error) {
	text := strings.Map(func(c rune) rune {
		switch {
		case strings.ContainsRune(" \t\r\n-", c):
			return -1
		case c >= 'a' && c <= 'z':
			return c - 'a' + 'A'
		case c == '0':
			return 'O'
		case c == '1':
			return 'I'
		case c == '8':
			return 'B'
		}
		return c
	}, typed)
	if len(text) != recoveryKeyChars+recoveryCheckChars {
		return nil, ErrRecoveryKeyTypo
	}
	key, err := b32.DecodeString(text[:recoveryKeyChars])
	// Writing the key again checks the checksum, and also the unused bits of
	// the last character, which decoding ignores.
	if err != nil || recoveryKeyText(key) != text {
		return nil, ErrRecoveryKeyTypo
	}
	return key, nil
}

// recoveryKeyText writes a recovery key with its checksum, without dashes.
func recoveryKeyText(key []byte) string {
	sum := sha256.Sum256(key)
	return b32.EncodeToString(key) + b32.EncodeToString(sum[:])[:recoveryCheckChars]
}
