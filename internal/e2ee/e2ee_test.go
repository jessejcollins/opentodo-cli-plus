package e2ee

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 3394 §4.6: wrap 256 bits of key data with a 256-bit KEK.
func TestKeyWrapRFC3394(t *testing.T) {
	kek := unhex(t, "000102030405060708090A0B0C0D0E0F101112131415161718191A1B1C1D1E1F")
	key := unhex(t, "00112233445566778899AABBCCDDEEFF000102030405060708090A0B0C0D0E0F")
	want := unhex(t, "28C9F404C4B810F4CBCCB35CFB87F8263F5786E2D80ED326CBC7F0E71A99F43BFB988B9B7A02DD21")
	got, err := wrap(kek, key)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("wrap = %X, %v; want %X", got, err, want)
	}
	back, err := unwrap(kek, got)
	if err != nil || !bytes.Equal(back, key) {
		t.Fatalf("unwrap = %X, %v", back, err)
	}
	kek[0] ^= 1
	if _, err := unwrap(kek, got); !errors.Is(err, ErrWrongSecret) {
		t.Fatalf("unwrap with wrong KEK: %v", err)
	}
}

// Interoperability vectors published by OpenTodo
// (web/src/lib/e2ee.vectors.json in github.com/OpenTodoApp/OpenTodo).
var testKey = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func TestOpenTodoContentVectors(t *testing.T) {
	key := unhex(t, testKey)
	cases := []struct{ id, field, plaintext, value string }{
		{"t1", "title", "Dentist", "enc:v1:oKGio6Slpqeoqaqron0SWSy4dh8xioWkMvJuPN5GjNypnM8"},
		{"t1", "title", "Dentist", "enc:v2:AAAAAAAAAAFQUVJTVFVWV1hZWlvWQlgAjSPN8whbK2EYCCxE-T_OwyJZYA"},
		{"6b9f2c1e-3d4a-4f8b-9c2d-1e3f4a5b6c7d", "description", "Ask about the crown — café, 🦷",
			"enc:v2:AAABmraX6ABgYWJjZGVmZ2hpamurqPB12iLsGgg2jUMXraIxSQLnqWbkpvnAwOav1d7X-C0_j68e8X_xgxLD86Qg3c5O2w8"},
	}
	for _, c := range cases {
		got, err := Open(key, "task", c.id, c.field, c.value)
		if err != nil || got != c.plaintext {
			t.Errorf("Open(%s) = %q, %v; want %q", c.value[:12], got, err, c.plaintext)
		}
		// Bound to its location: another field or id must fail.
		if _, err := Open(key, "task", c.id, "other", c.value); !errors.Is(err, ErrDecrypt) {
			t.Errorf("Open in another field: %v", err)
		}
	}
	v, err := sealV1(key, unhex(t, "a0a1a2a3a4a5a6a7a8a9aaab"), "task", "t1", "title", "Dentist")
	if err != nil || v != cases[0].value {
		t.Errorf("sealV1 = %q, %v", v, err)
	}
}

func TestOpenTodoPassphraseVector(t *testing.T) {
	rec := KeyRecord{
		KDF: 1, Iterations: 1000,
		Salt:                b64.EncodeToString(unhex(t, "101112131415161718191a1b1c1d1e1f")),
		WrappedByPassphrase: "IhPkjEwMwQjIq6ZCtz4_Qy82U3YOqmvFEdWDSV6W3c8-ToyYBwgXbA",
	}
	want := unhex(t, "404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f")
	got, err := unlockWithPassphrase(rec, "correct horse battery staple", 1000)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("unlock = %x, %v", got, err)
	}
	if _, err := unlockWithPassphrase(rec, "wrong horse", 1000); !errors.Is(err, ErrWrongSecret) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	// The public entry point refuses a record weaker than the apps write.
	if _, err := UnlockWithPassphrase(rec, "correct horse battery staple"); err == nil {
		t.Fatal("accepted 1000 iterations")
	}
}

func TestOpenTodoRecoveryVector(t *testing.T) {
	rec := KeyRecord{KDF: 1, WrappedByRecovery: "LCFihcp0aqAZBq7Cl9C3ZQbzk03iDPjbEPS6-nUmlKdywd1DzgriFw"}
	text := "QCAY-FA4E-QWDI-PCEJ-RKFY-ZDMO-R6IJ-DEUT-SSKZ-NF4Y-TGNJ-XHE5-T2PQ-QLMG"
	want := unhex(t, "404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f")
	got, err := UnlockWithRecoveryKey(rec, text)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("unlock = %x, %v", got, err)
	}
	raw, err := ParseRecoveryKey("qcay fa4e qwdi pcej rkfy zdmo r6ij deut sskz nf4y tgnj xhe5 t2pq qlmg")
	if err != nil || hex.EncodeToString(raw) != "808182838485868788898a8b8c8d8e8f909192939495969798999a9b9c9d9e9f" {
		t.Fatalf("ParseRecoveryKey = %x, %v", raw, err)
	}
	if _, err := ParseRecoveryKey(text[:len(text)-1] + "A"); !errors.Is(err, ErrRecoveryKey) {
		t.Fatalf("bad checksum accepted: %v", err)
	}
}

func TestSealRoundTrip(t *testing.T) {
	key := unhex(t, testKey)
	v, err := Seal(key, "label", "l1", "name", "errands")
	if err != nil || !IsCiphertext(v) {
		t.Fatalf("Seal = %q, %v", v, err)
	}
	if got, err := Open(key, "label", "l1", "name", v); err != nil || got != "errands" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if _, err := Open(key, "label", "l2", "name", v); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("Open with another id: %v", err)
	}
	if _, err := base64.RawURLEncoding.DecodeString(v[len(prefixV1):]); err != nil {
		t.Fatalf("not base64url without padding: %v", err)
	}
}
