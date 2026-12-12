// Package e2ee implements OpenTodo's end-to-end encryption on the client, as
// specified in OpenTodo's docs/e2ee.md:
//
//   - The account key is 32 random bytes (AES-256-GCM), stored on the server
//     only wrapped (AES-KW, RFC 3394) under a passphrase key (PBKDF2-HMAC-
//     SHA-256 over the NFC-normalized passphrase) and under a recovery key
//     (HKDF-SHA-256 of 32 random bytes).
//   - A content value is "enc:v1:" + base64url(nonce‖ciphertext‖tag) with
//     additional data entity\0id\0field, or "enc:v2:" + base64url(stamp(8)‖
//     nonce‖ciphertext‖tag) with additional data
//     "opentodo/e2ee/v2"\0entity\0id\0field\0‖stamp.
//
// The passphrase, recovery key and account key never leave this machine.
package e2ee

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	// KeySize is the account key's size in bytes (AES-256).
	KeySize = 32

	prefixV1  = "enc:v1:"
	prefixV2  = "enc:v2:"
	nonceSize = 12
	tagSize   = 16
	stampSize = 8

	kdfPBKDF2SHA256 = 1
	minIterations   = 600_000
	maxIterations   = 10_000_000
	recoveryInfo    = "opentodo/e2ee/recovery-kek/v1"
)

// Errors callers may want to tell apart.
var (
	ErrDecrypt       = errors.New("cannot decrypt this value")
	ErrWrongSecret   = errors.New("the passphrase or recovery key is not correct")
	ErrRecoveryKey   = errors.New("this is not a valid recovery key; check for typos")
	ErrNotCiphertext = errors.New("not an encrypted value")
)

var b64 = base64.RawURLEncoding

// IsCiphertext reports whether s is an encrypted content value.
func IsCiphertext(s string) bool {
	return strings.HasPrefix(s, prefixV1) || strings.HasPrefix(s, prefixV2)
}

// KeyRecord is the server's wrapped-key record (GET /api/v1/encryption/keys).
type KeyRecord struct {
	Version             int    `json:"version"`
	KDF                 int    `json:"kdf"`
	Salt                string `json:"salt"`
	Iterations          int    `json:"iterations"`
	WrappedByPassphrase string `json:"wrappedByPassphrase"`
	WrappedByRecovery   string `json:"wrappedByRecovery"`
	CreatedAt           int64  `json:"createdAt"`
	UpdatedAt           int64  `json:"updatedAt"`
}

// UnlockWithPassphrase unwraps the account key with the account passphrase.
// The record's derivation parameters are checked first, so a hostile server
// can neither weaken the derivation nor make it hang.
func UnlockWithPassphrase(rec KeyRecord, passphrase string) ([]byte, error) {
	return unlockWithPassphrase(rec, passphrase, minIterations)
}

func unlockWithPassphrase(rec KeyRecord, passphrase string, minIter int) ([]byte, error) {
	if rec.KDF != kdfPBKDF2SHA256 {
		return nil, fmt.Errorf("unsupported key derivation %d; update otclip", rec.KDF)
	}
	if rec.Iterations < minIter || rec.Iterations > maxIterations {
		return nil, fmt.Errorf("the key record's iteration count (%d) is outside the accepted range; ask the server operator to check the server", rec.Iterations)
	}
	salt, err := b64.DecodeString(rec.Salt)
	if err != nil {
		return nil, errors.New("the key record's salt is malformed")
	}
	wrapped, err := b64.DecodeString(rec.WrappedByPassphrase)
	if err != nil {
		return nil, ErrWrongSecret
	}
	kek, err := pbkdf2.Key(sha256.New, norm.NFC.String(passphrase), salt, rec.Iterations, KeySize)
	if err != nil {
		return nil, err
	}
	return unwrap(kek, wrapped)
}

// UnlockWithRecoveryKey unwraps the account key with the recovery key text
// (56 base32 characters, usually in groups of four).
func UnlockWithRecoveryKey(rec KeyRecord, text string) ([]byte, error) {
	if rec.KDF != kdfPBKDF2SHA256 {
		return nil, fmt.Errorf("unsupported key derivation %d; update otclip", rec.KDF)
	}
	raw, err := ParseRecoveryKey(text)
	if err != nil {
		return nil, err
	}
	kek, err := hkdf.Key(sha256.New, raw, make([]byte, 32), recoveryInfo, KeySize)
	if err != nil {
		return nil, err
	}
	wrapped, err := b64.DecodeString(rec.WrappedByRecovery)
	if err != nil {
		return nil, ErrWrongSecret
	}
	return unwrap(kek, wrapped)
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// ParseRecoveryKey reads a typed recovery key: case, spaces and dashes are
// ignored, and 0, 1, 8 are read as O, I, B. The last four characters are a
// checksum: the first four base32 characters of SHA-256(key).
func ParseRecoveryKey(text string) ([]byte, error) {
	var sb strings.Builder
	for _, r := range strings.ToUpper(text) {
		switch r {
		case ' ', '\t', '\r', '\n', '-':
		case '0':
			sb.WriteRune('O')
		case '1':
			sb.WriteRune('I')
		case '8':
			sb.WriteRune('B')
		default:
			sb.WriteRune(r)
		}
	}
	s := sb.String()
	if len(s) != 56 {
		return nil, ErrRecoveryKey
	}
	raw, err := b32.DecodeString(s[:52])
	if err != nil || len(raw) < KeySize {
		return nil, ErrRecoveryKey
	}
	raw = raw[:KeySize]
	if b32.EncodeToString(raw) != s[:52] {
		return nil, ErrRecoveryKey
	}
	sum := sha256.Sum256(raw)
	if b32.EncodeToString(sum[:3])[:4] != s[52:] {
		return nil, ErrRecoveryKey
	}
	return raw, nil
}

// Open decrypts a v1 or v2 content value stored in entity/id/field.
func Open(key []byte, entity, id, field, value string) (string, error) {
	g, err := newGCM(key)
	if err != nil {
		return "", err
	}
	switch {
	case strings.HasPrefix(value, prefixV1):
		body, err := b64.DecodeString(value[len(prefixV1):])
		if err != nil || len(body) < nonceSize+tagSize {
			return "", ErrDecrypt
		}
		pt, err := g.Open(nil, body[:nonceSize], body[nonceSize:], aadV1(entity, id, field))
		if err != nil {
			return "", ErrDecrypt
		}
		return string(pt), nil
	case strings.HasPrefix(value, prefixV2):
		body, err := b64.DecodeString(value[len(prefixV2):])
		if err != nil || len(body) < stampSize+nonceSize+tagSize {
			return "", ErrDecrypt
		}
		stamp := body[:stampSize]
		nonce := body[stampSize : stampSize+nonceSize]
		pt, err := g.Open(nil, nonce, body[stampSize+nonceSize:], aadV2(entity, id, field, stamp))
		if err != nil {
			return "", ErrDecrypt
		}
		return string(pt), nil
	}
	return "", ErrNotCiphertext
}

// Seal encrypts plaintext for entity/id/field as a v1 value, the format
// OpenTodo's apps write.
func Seal(key []byte, entity, id, field, plaintext string) (string, error) {
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return sealV1(key, nonce, entity, id, field, plaintext)
}

func sealV1(key, nonce []byte, entity, id, field, plaintext string) (string, error) {
	g, err := newGCM(key)
	if err != nil {
		return "", err
	}
	out := g.Seal(append([]byte(nil), nonce...), nonce, []byte(plaintext), aadV1(entity, id, field))
	return prefixV1 + b64.EncodeToString(out), nil
}

func aadV1(entity, id, field string) []byte {
	return []byte(entity + "\x00" + id + "\x00" + field)
}

func aadV2(entity, id, field string, stamp []byte) []byte {
	return append([]byte("opentodo/e2ee/v2\x00"+entity+"\x00"+id+"\x00"+field+"\x00"), stamp...)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("account key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// kwIV is RFC 3394's default initial value.
var kwIV = [8]byte{0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6, 0xA6}

// wrap is AES Key Wrap (RFC 3394 §2.2.1).
func wrap(kek, key []byte) ([]byte, error) {
	if len(key)%8 != 0 || len(key) < 16 {
		return nil, errors.New("key wrap: key data must be a multiple of 8 bytes, at least 16")
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	n := len(key) / 8
	a := kwIV
	r := make([]byte, len(key))
	copy(r, key)
	var buf [16]byte
	for j := 0; j <= 5; j++ {
		for i := 1; i <= n; i++ {
			copy(buf[:8], a[:])
			copy(buf[8:], r[(i-1)*8:i*8])
			block.Encrypt(buf[:], buf[:])
			t := uint64(n*j + i)
			binary.BigEndian.PutUint64(a[:], binary.BigEndian.Uint64(buf[:8])^t)
			copy(r[(i-1)*8:i*8], buf[8:])
		}
	}
	return append(a[:], r...), nil
}

// unwrap is AES Key Unwrap (RFC 3394 §2.2.2); a wrong KEK fails the IV check.
func unwrap(kek, wrapped []byte) ([]byte, error) {
	if len(wrapped)%8 != 0 || len(wrapped) < 24 {
		return nil, ErrWrongSecret
	}
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	n := len(wrapped)/8 - 1
	var a [8]byte
	copy(a[:], wrapped[:8])
	r := make([]byte, n*8)
	copy(r, wrapped[8:])
	var buf [16]byte
	for j := 5; j >= 0; j-- {
		for i := n; i >= 1; i-- {
			t := uint64(n*j + i)
			binary.BigEndian.PutUint64(buf[:8], binary.BigEndian.Uint64(a[:])^t)
			copy(buf[8:], r[(i-1)*8:i*8])
			block.Decrypt(buf[:], buf[:])
			copy(a[:], buf[:8])
			copy(r[(i-1)*8:i*8], buf[8:])
		}
	}
	if subtle.ConstantTimeCompare(a[:], kwIV[:]) != 1 {
		return nil, ErrWrongSecret
	}
	if len(r) != KeySize {
		return nil, ErrWrongSecret
	}
	return r, nil
}

// NewPassphraseRecord wraps accountKey under passphrase, as a device does when
// it turns encryption on. otclip never creates records on a real server; this
// exists for tests and the fake server.
func NewPassphraseRecord(passphrase string, accountKey []byte, iterations int) (KeyRecord, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return KeyRecord{}, err
	}
	kek, err := pbkdf2.Key(sha256.New, norm.NFC.String(passphrase), salt, iterations, KeySize)
	if err != nil {
		return KeyRecord{}, err
	}
	wrapped, err := wrap(kek, accountKey)
	if err != nil {
		return KeyRecord{}, err
	}
	return KeyRecord{
		Version: 1, KDF: kdfPBKDF2SHA256, Salt: b64.EncodeToString(salt), Iterations: iterations,
		WrappedByPassphrase: b64.EncodeToString(wrapped),
		WrappedByRecovery:   b64.EncodeToString(wrapped), // not a real recovery wrap
	}, nil
}
