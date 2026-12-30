package e2ee

import (
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"golang.org/x/text/unicode/norm"
)

const (
	// kdfVersion is the way of making wrapping keys that this package knows.
	kdfVersion = 1
	// recoveryInfo is the HKDF info text for the recovery key.
	recoveryInfo = "opentodo/e2ee/recovery-kek/v1"

	wrappingKeySize = 32
	saltSize        = 16

	// Fewer iterations would let whoever has the record guess the passphrase
	// cheaply; more would keep otclip busy for minutes.
	minIterations = 600_000
	maxIterations = 10_000_000
)

var (
	// ErrWrongSecret means that the passphrase or the recovery key doesn't
	// open the key record, most likely because it was mistyped.
	ErrWrongSecret = errors.New("wrong passphrase or recovery key: check it for typos and try again")

	errDamagedRecord = errors.New("the server sent a damaged encryption key record: ask the server's operator to look into it")
)

// KeyRecord is what the server keeps of the account key: the key wrapped under
// the passphrase and, separately, under the recovery key. Times are in
// milliseconds.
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

// Unlock returns the account key, opened with the encryption passphrase. The
// error is ErrWrongSecret when the passphrase is wrong; after any other error
// the record is at fault, and another passphrase won't help.
func (r KeyRecord) Unlock(passphrase string) ([]byte, error) {
	if err := r.checkKDF(); err != nil {
		return nil, err
	}
	if r.Iterations < minIterations {
		return nil, fmt.Errorf("not using the server's encryption key record: its %d iterations, fewer than %d, would make your passphrase easy to guess; ask the server's operator to look into it", r.Iterations, minIterations)
	}
	if r.Iterations > maxIterations {
		return nil, fmt.Errorf("not using the server's encryption key record: its %d iterations, more than %d, would take too long; ask the server's operator to look into it", r.Iterations, maxIterations)
	}
	return r.unlock(passphrase)
}

// unlock is Unlock without the limits on the iterations, which tests would
// have to wait for.
func (r KeyRecord) unlock(passphrase string) ([]byte, error) {
	salt, err := b64.DecodeString(r.Salt)
	if err != nil || len(salt) == 0 {
		return nil, errDamagedRecord
	}
	wrapped, err := decodeWrappedKey(r.WrappedByPassphrase)
	if err != nil {
		return nil, err
	}
	kek, err := passphraseKEK(passphrase, salt, r.Iterations)
	if err != nil {
		return nil, err
	}
	return unwrapKey(kek, wrapped)
}

// Recover returns the account key, opened with the recovery key as the user
// typed it. The error is ErrRecoveryKeyTypo when that can't be a recovery key,
// and ErrWrongSecret when it is one, but not this account's.
func (r KeyRecord) Recover(recoveryKey string) ([]byte, error) {
	if err := r.checkKDF(); err != nil {
		return nil, err
	}
	wrapped, err := decodeWrappedKey(r.WrappedByRecovery)
	if err != nil {
		return nil, err
	}
	secret, err := parseRecoveryKey(recoveryKey)
	if err != nil {
		return nil, err
	}
	kek, err := recoveryKEK(secret)
	if err != nil {
		return nil, err
	}
	return unwrapKey(kek, wrapped)
}

func (r KeyRecord) checkKDF() error {
	if r.KDF != kdfVersion {
		return fmt.Errorf("this version of otclip can't unlock the account, because its encryption key is protected in a way it doesn't know (kdf %d): update otclip and try again", r.KDF)
	}
	return nil
}

// decodeWrappedKey refuses anything that can't be a wrapped account key, so
// that a damaged record isn't mistaken for a wrong passphrase.
func decodeWrappedKey(s string) ([]byte, error) {
	wrapped, err := b64.DecodeString(s)
	if err != nil || len(wrapped) != KeySize+registerSize {
		return nil, errDamagedRecord
	}
	return wrapped, nil
}

// passphraseKEK makes the wrapping key of a passphrase. The passphrase is
// normalized because keyboards differ in how they write an accented letter.
func passphraseKEK(passphrase string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, norm.NFC.String(passphrase), salt, iterations, wrappingKeySize)
}

// recoveryKEK makes the wrapping key of a recovery key.
func recoveryKEK(recoveryKey []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, recoveryKey, make([]byte, sha256.Size), recoveryInfo, wrappingKeySize)
}

// NewKeyRecord makes the record of a new account, for the fake server and
// tests: OpenTodo makes the real ones. Nobody gets to know its recovery key,
// and the caller sets its times.
func NewKeyRecord(passphrase string, accountKey []byte, iterations int) (KeyRecord, error) {
	if err := checkKeySize(accountKey); err != nil {
		return KeyRecord{}, err
	}
	if iterations < 1 {
		return KeyRecord{}, fmt.Errorf("a key record needs at least 1 iteration, not %d", iterations)
	}
	salt := randomBytes(saltSize)
	kek, err := passphraseKEK(passphrase, salt, iterations)
	if err != nil {
		return KeyRecord{}, err
	}
	byPassphrase, err := wrapKey(kek, accountKey)
	if err != nil {
		return KeyRecord{}, err
	}
	if kek, err = recoveryKEK(randomBytes(recoveryKeySize)); err != nil {
		return KeyRecord{}, err
	}
	byRecovery, err := wrapKey(kek, accountKey)
	if err != nil {
		return KeyRecord{}, err
	}
	return KeyRecord{
		Version:             1,
		KDF:                 kdfVersion,
		Salt:                b64.EncodeToString(salt),
		Iterations:          iterations,
		WrappedByPassphrase: b64.EncodeToString(byPassphrase),
		WrappedByRecovery:   b64.EncodeToString(byRecovery),
	}, nil
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails: it ends the program instead
	return b
}
