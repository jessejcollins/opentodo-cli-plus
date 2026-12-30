package e2ee

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestUnlockKnownAnswers(t *testing.T) {
	for _, c := range []struct{ passphrase, salt, wrapped string }{
		{"purple teapot on a bicycle", "gLFbHjvBviwzqSpFFWrvrg", "XLGKuhYxZV6x_JKyI32jgknLHz0Smnz2HNL4pMxTtkcOBgEHMr9chQ"},
		{"Cafe\u0301 au lait", "AggLwruD6Oc7E6VWYsfw5Q", "b788jTMSkhauVyaLI9J7wbYil83YclU37_OnYbWdEruBP68oSL5T7A"},
	} {
		rec := KeyRecord{Version: 1, KDF: 1, Salt: c.salt, Iterations: 600_000, WrappedByPassphrase: c.wrapped}
		if got, err := rec.Unlock(c.passphrase); err != nil || !bytes.Equal(got, testKey) {
			t.Errorf("Unlock(%q) = %x, %v", c.passphrase, got, err)
		}
	}
}

func TestRecoverKnownAnswer(t *testing.T) {
	rec := KeyRecord{Version: 1, KDF: 1, WrappedByRecovery: "-r-3GvBttW-1gJLs8FR0ZW0tOzavC6XRF8lS_e3yqHzq4SrEiKfsEw"}
	if got, err := rec.Recover(testRecoveryKey); err != nil || !bytes.Equal(got, testKey) {
		t.Errorf("Recover = %x, %v", got, err)
	}
}

// testRecord is a record that unlocks quickly, but not through Unlock.
func testRecord(t *testing.T, passphrase string) KeyRecord {
	t.Helper()
	rec, err := NewKeyRecord(passphrase, testKey, 2)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// Computers differ in how they write é: as one character, or as an e and an
// accent.
func TestUnlockNormalizesPassphrase(t *testing.T) {
	const composed, decomposed = "Caf\u00e9 au lait", "Cafe\u0301 au lait"
	for made, typed := range map[string]string{composed: decomposed, decomposed: composed} {
		if got, err := testRecord(t, made).unlock(typed); err != nil || !bytes.Equal(got, testKey) {
			t.Errorf("made with %+q, unlock(%+q) = %x, %v", made, typed, got, err)
		}
	}
}

func TestUnlockWrongPassphrase(t *testing.T) {
	rec := testRecord(t, "right")
	for _, typed := range []string{"wrong", "Right", "right ", ""} {
		if got, err := rec.unlock(typed); !errors.Is(err, ErrWrongSecret) || got != nil {
			t.Errorf("unlock(%q) = %x, %v, want ErrWrongSecret", typed, got, err)
		}
	}
}

func TestRecoverWrongKey(t *testing.T) {
	rec := testRecord(t, "right")
	if got, err := rec.Recover(testRecoveryKey); !errors.Is(err, ErrWrongSecret) || got != nil {
		t.Errorf("another account's recovery key: %x, %v, want ErrWrongSecret", got, err)
	}
	if got, err := rec.Recover(testRecoveryKey[1:]); !errors.Is(err, ErrRecoveryKeyTypo) || got != nil {
		t.Errorf("a typo: %x, %v, want ErrRecoveryKeyTypo", got, err)
	}
}

func TestUnlockLimitsIterations(t *testing.T) {
	rec := testRecord(t, "right")
	// The last one would take minutes, so it also shows that nothing is
	// derived first.
	for _, n := range []int{-1, 0, 2, 599_999, 10_000_001, math.MaxInt32} {
		rec.Iterations = n
		got, err := rec.Unlock("right")
		if err == nil || got != nil || errors.Is(err, ErrWrongSecret) {
			t.Errorf("%d iterations: Unlock = %x, %v, want a refusal", n, got, err)
		} else if !strings.Contains(err.Error(), "operator") {
			t.Errorf("%d iterations: %q doesn't say whom to ask", n, err)
		}
	}
	// The limits themselves are allowed: these get as far as the salt.
	rec.Salt = "damaged!"
	for _, n := range []int{600_000, 10_000_000} {
		rec.Iterations = n
		if _, err := rec.Unlock("right"); !errors.Is(err, errDamagedRecord) {
			t.Errorf("%d iterations were refused: %v", n, err)
		}
	}
}

func TestUnknownKDF(t *testing.T) {
	for _, kdf := range []int{0, 2, -1} {
		rec := testRecord(t, "right")
		rec.KDF, rec.Iterations = kdf, 600_000
		_, unlockErr := rec.Unlock("right")
		_, recoverErr := rec.Recover(testRecoveryKey)
		for _, err := range []error{unlockErr, recoverErr} {
			if err == nil || errors.Is(err, ErrWrongSecret) || !strings.Contains(err.Error(), "update otclip") {
				t.Errorf("kdf %d: %v, want advice to update", kdf, err)
			}
		}
	}
}

// A damaged record is not the user's typo, so it must not ask for the
// passphrase again.
func TestDamagedRecord(t *testing.T) {
	kek, err := passphraseKEK("right", []byte("salt"), 2)
	if err != nil {
		t.Fatal(err)
	}
	short, err := wrapKey(kek, testKey[:24])
	if err != nil {
		t.Fatal(err)
	}
	good := testRecord(t, "right")
	for what, damage := range map[string]func(*KeyRecord){
		"no salt":         func(r *KeyRecord) { r.Salt = "" },
		"salt not base64": func(r *KeyRecord) { r.Salt = "a+b/" },
		"no key":          func(r *KeyRecord) { r.WrappedByPassphrase = "" },
		"key not base64":  func(r *KeyRecord) { r.WrappedByPassphrase = "!" + r.WrappedByPassphrase[1:] },
		"key cut short":   func(r *KeyRecord) { r.WrappedByPassphrase = r.WrappedByPassphrase[:40] },
		// This one unwraps, but to 24 bytes.
		"another key": func(r *KeyRecord) {
			r.Salt, r.WrappedByPassphrase = b64.EncodeToString([]byte("salt")), b64.EncodeToString(short)
		},
	} {
		rec := good
		damage(&rec)
		if got, err := rec.unlock("right"); err == nil || got != nil || errors.Is(err, ErrWrongSecret) {
			t.Errorf("%s: unlock = %x, %v", what, got, err)
		}
	}
	for _, wrapped := range []string{"", "!", b64.EncodeToString(short)} {
		rec := good
		rec.WrappedByRecovery = wrapped
		if got, err := rec.Recover(testRecoveryKey); err == nil || got != nil || errors.Is(err, ErrWrongSecret) || errors.Is(err, ErrRecoveryKeyTypo) {
			t.Errorf("recovery part %q: Recover = %x, %v", wrapped, got, err)
		}
	}
}

func TestNewKeyRecord(t *testing.T) {
	a, b := testRecord(t, "right"), testRecord(t, "right")
	if a.Version != 1 || a.KDF != 1 || a.Iterations != 2 {
		t.Errorf("record = %+v", a)
	}
	if salt, err := b64.DecodeString(a.Salt); err != nil || len(salt) != 16 {
		t.Errorf("salt = %x, %v, want 16 bytes", salt, err)
	}
	if a.Salt == b.Salt || a.WrappedByPassphrase == b.WrappedByPassphrase || a.WrappedByRecovery == b.WrappedByRecovery {
		t.Error("two records share a random part")
	}
	if got, err := a.unlock("right"); err != nil || !bytes.Equal(got, testKey) {
		t.Errorf("unlock = %x, %v", got, err)
	}
	if _, err := NewKeyRecord("right", testKey[:16], 2); err == nil {
		t.Error("took an account key of 16 bytes")
	}
	if _, err := NewKeyRecord("right", testKey, 0); err == nil {
		t.Error("took 0 iterations")
	}
}

func TestKeyRecordJSON(t *testing.T) {
	const text = `{"version":3,"kdf":1,"salt":"c2FsdA","iterations":600000,"wrappedByPassphrase":"cA","wrappedByRecovery":"cg","createdAt":1798000000000,"updatedAt":1798502400000}`
	want := KeyRecord{Version: 3, KDF: 1, Salt: "c2FsdA", Iterations: 600_000, WrappedByPassphrase: "cA",
		WrappedByRecovery: "cg", CreatedAt: 1798000000000, UpdatedAt: 1798502400000}
	var got KeyRecord
	if err := json.Unmarshal([]byte(text), &got); err != nil || got != want {
		t.Errorf("read %+v, %v, want %+v", got, err, want)
	}
	if out, err := json.Marshal(want); err != nil || string(out) != text {
		t.Errorf("wrote %s, %v, want %s", out, err, text)
	}
}
