// Package e2ee is OpenTodo's end-to-end encryption: it reads and writes
// encrypted values, unlocks the account key with the passphrase or the
// recovery key, and keeps that key on this computer.
//
// The encrypted values and the key record come from the server, which isn't
// trusted: either may be damaged or made up.
package e2ee

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// KeySize is the length of an account key, in bytes.
const KeySize = 32

const (
	prefixV1 = "enc:v1:"
	prefixV2 = "enc:v2:"

	// contextV2 begins the additional data of a v2 value.
	contextV2 = "opentodo/e2ee/v2"
	// stampSize is the length of the time a v2 value begins with, in bytes.
	stampSize = 8
)

var (
	// ErrNotCiphertext is what Open returns for a value that isn't encrypted,
	// or not in a format this version of otclip knows.
	ErrNotCiphertext = errors.New("this is not an encrypted value")
	// ErrDecrypt is what Open returns for an encrypted value it can't read.
	ErrDecrypt = errors.New("this value could not be decrypted: it is damaged, belongs to something else, or was encrypted with another key")
)

// b64 is how OpenTodo writes bytes as text. It is strict so that the same
// bytes are never accepted in two spellings.
var b64 = base64.RawURLEncoding.Strict()

// IsCiphertext reports whether s says it is an encrypted value. Whether it can
// be decrypted is for Open to find out.
func IsCiphertext(s string) bool {
	return strings.HasPrefix(s, prefixV1) || strings.HasPrefix(s, prefixV2)
}

// Seal encrypts plaintext for one field of one record, such as the "title" of
// the "task" with this id. It can only be opened as that field of that record.
func Seal(key []byte, entity, id, field, plaintext string) (string, error) {
	if !utf8.ValidString(plaintext) {
		// Open would refuse it, so writing it would lose the text.
		return "", errors.New("this text can't be encrypted because it isn't valid UTF-8")
	}
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}
	sealed := aead.Seal(nil, nil, []byte(plaintext), []byte(place(entity, id, field)))
	return prefixV1 + b64.EncodeToString(sealed), nil
}

// Open decrypts a value that was encrypted for this field of this record. The
// error is ErrNotCiphertext when IsCiphertext is false for value, and
// ErrDecrypt when it is true but the value can't be read.
func Open(key []byte, entity, id, field, value string) (string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}
	if !IsCiphertext(value) {
		return "", ErrNotCiphertext
	}
	format, encoded := value[:len(prefixV1)], value[len(prefixV1):] // both prefixes have this length
	sealed, err := b64.DecodeString(encoded)
	if err != nil {
		return "", ErrDecrypt
	}
	additional := place(entity, id, field)
	if format == prefixV2 {
		if len(sealed) < stampSize {
			return "", ErrDecrypt
		}
		stamp := string(sealed[:stampSize])
		sealed = sealed[stampSize:]
		additional = contextV2 + "\x00" + additional + "\x00" + stamp
	}
	plaintext, err := aead.Open(nil, nil, sealed, []byte(additional))
	if err != nil || !utf8.Valid(plaintext) {
		return "", ErrDecrypt
	}
	return string(plaintext), nil
}

// place names the field a value belongs to. It is authenticated with the
// value, so that the server can't swap two values without Open noticing.
func place(entity, id, field string) string {
	return entity + "\x00" + id + "\x00" + field
}

// newAEAD returns the cipher for values. It puts a new random nonce before
// each ciphertext, and takes it from there to decrypt.
func newAEAD(key []byte) (cipher.AEAD, error) {
	if err := checkKeySize(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// checkKeySize refuses the shorter keys that AES would accept too.
func checkKeySize(key []byte) error {
	if len(key) != KeySize {
		return fmt.Errorf("an account key has %d bytes, not %d", KeySize, len(key))
	}
	return nil
}
