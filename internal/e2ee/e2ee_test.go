package e2ee

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// testKey is the account key of the known answers.
var testKey = unhex("01aecb9889463633c9270db4b07ed3a0fabd22434bbfdbe400e4cda488d4f814")

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

type field struct{ entity, id, name string }

var knownValues = []struct {
	field
	plaintext, v1, v2 string
}{
	{field{"task", "task-1", "title"}, "Water the plants",
		"enc:v1:M_rx8Dm4eb-_1LDvV9avLOLxdVghAu79RswlJ5gm4gV4WEL0nkSpmMh8Kso",
		"enc:v2:AAABor8YwAAz-vHwObh5v7_UsO9X1q8s4vF1WCEC7v1GzCUnqWkr7j_tfLGQXzRK-u7-NQ"},
	{field{"task", "task-2", "description"}, "Crème brûlée 🍮\nfor two",
		"enc:v1:M_rx8Dm4eb-_1LDvQ8UY4f20IVI24SX95As0dNKSuVijxO_3-nqrSM8Jqyg5ORnUs5YqeMf7Dno",
		"enc:v2:AAABor8YwAAz-vHwObh5v7_UsO9DxRjh_bQhUjbhJf3kCzR00pK5WKPE7_f6eqtIIQ1qwotghFfrcwbjCCNrDw"},
	{field{"label", "label-1", "name"}, "",
		"enc:v1:M_rx8Dm4eb-_1LDvH-Tk2RUFr6P2omRyG4Pbxw",
		"enc:v2:AAABor8YwAAz-vHwObh5v7_UsO8rNJURfwMaYMh9iGGjyLa6"},
}

func TestOpenKnownAnswers(t *testing.T) {
	for _, k := range knownValues {
		for _, value := range []string{k.v1, k.v2} {
			if !IsCiphertext(value) {
				t.Errorf("IsCiphertext(%q) = false", value)
			}
			got, err := Open(testKey, k.entity, k.id, k.name, value)
			if err != nil || got != k.plaintext {
				t.Errorf("Open(%q) = %q, %v, want %q", value, got, err, k.plaintext)
			}
		}
	}
}

func TestSealOpens(t *testing.T) {
	for _, plaintext := range []string{"", "Water the plants", "Crème brûlée 🍮\nfor two", "a\x00b", strings.Repeat("long ", 10_000)} {
		value, err := Seal(testKey, "task", "task-1", "title", plaintext)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := Open(testKey, "task", "task-1", "title", value); err != nil || got != plaintext {
			t.Errorf("Open(Seal(%.20q)) = %.20q, %v", plaintext, got, err)
		}
	}
}

// Other clients have to read what Seal writes, so this takes it apart without
// the help of Open.
func TestSealFormat(t *testing.T) {
	value, err := Seal(testKey, "task", "task-1", "title", "Water the plants")
	if err != nil {
		t.Fatal(err)
	}
	encoded, ok := strings.CutPrefix(value, "enc:v1:")
	if !ok {
		t.Fatalf("Seal = %q, want a v1 value", value)
	}
	raw, err := b64.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(testKey)
	gcm, _ := cipher.NewGCM(block)
	got, err := gcm.Open(nil, raw[:12], raw[12:], []byte("task\x00task-1\x00title"))
	if err != nil || string(got) != "Water the plants" {
		t.Errorf("decrypted by hand: %q, %v", got, err)
	}
}

func TestSealUsesNewNonces(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		value, err := Seal(testKey, "task", "task-1", "title", "same")
		if err != nil {
			t.Fatal(err)
		}
		nonce := value[len(prefixV1):][:16]
		if seen[nonce] {
			t.Fatalf("nonce %s was used twice", nonce)
		}
		seen[nonce] = true
	}
}

func TestSealRefusesInvalidUTF8(t *testing.T) {
	if value, err := Seal(testKey, "task", "task-1", "title", "caf\xe9"); err == nil {
		t.Errorf("Seal = %q, want an error", value)
	}
}

func TestOpenRefusesMovedValues(t *testing.T) {
	k := knownValues[0]
	for _, value := range []string{k.v1, k.v2} {
		for _, f := range []field{
			{"task", "task-2", "title"},
			{"task", "task-1", "description"},
			{"project", "task-1", "title"},
			{"", "", ""},
		} {
			if got, err := Open(testKey, f.entity, f.id, f.name, value); !errors.Is(err, ErrDecrypt) {
				t.Errorf("Open(%v, %q) = %q, %v, want ErrDecrypt", f, value, got, err)
			}
		}
	}
}

func TestOpenRefusesAnotherKey(t *testing.T) {
	other := bytes.Clone(testKey)
	other[31] ^= 1
	for _, k := range knownValues {
		for _, value := range []string{k.v1, k.v2} {
			if got, err := Open(other, k.entity, k.id, k.name, value); !errors.Is(err, ErrDecrypt) {
				t.Errorf("Open(%q) = %q, %v, want ErrDecrypt", value, got, err)
			}
		}
	}
}

func TestOpenRefusesDamagedValues(t *testing.T) {
	for _, k := range knownValues {
		open := func(what, value string) {
			t.Helper()
			if got, err := Open(testKey, k.entity, k.id, k.name, value); !errors.Is(err, ErrDecrypt) {
				t.Errorf("%s: Open(%q) = %q, %v, want ErrDecrypt", what, value, got, err)
			}
		}
		for _, value := range []string{k.v1, k.v2} {
			prefix, encoded := value[:7], value[7:]
			raw, err := b64.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			for i := range raw {
				// Any bit counts: of the stamp, nonce, ciphertext and tag.
				changed := bytes.Clone(raw)
				changed[i] ^= 0x10
				open("changed", prefix+b64.EncodeToString(changed))
				open("cut short", prefix+b64.EncodeToString(raw[:i]))
			}
			open("longer", prefix+b64.EncodeToString(append(bytes.Clone(raw), 0)))
			open("not base64", prefix+"!"+encoded[1:])
			open("padded", value+"=")
		}
		open("v1 as v2", "enc:v2:"+k.v1[7:])
		open("v2 as v1", "enc:v1:"+k.v2[7:])
	}
}

func TestOpenRefusesInvalidUTF8(t *testing.T) {
	aead, err := newAEAD(testKey)
	if err != nil {
		t.Fatal(err)
	}
	sealed := aead.Seal(nil, nil, []byte("caf\xe9"), []byte("task\x00task-1\x00title"))
	if got, err := Open(testKey, "task", "task-1", "title", "enc:v1:"+b64.EncodeToString(sealed)); !errors.Is(err, ErrDecrypt) {
		t.Errorf("Open = %q, %v, want ErrDecrypt", got, err)
	}
}

func TestNotCiphertext(t *testing.T) {
	for _, value := range []string{"", "Water the plants", "enc:", "enc:v1", "enc:v3:AAAA", "ENC:V1:AAAA", " " + knownValues[0].v1} {
		if IsCiphertext(value) {
			t.Errorf("IsCiphertext(%q) = true", value)
		}
		if got, err := Open(testKey, "task", "task-1", "title", value); !errors.Is(err, ErrNotCiphertext) {
			t.Errorf("Open(%q) = %q, %v, want ErrNotCiphertext", value, got, err)
		}
	}
	if !IsCiphertext("enc:v1:") || !IsCiphertext("enc:v2:not base64") {
		t.Error("IsCiphertext looks at more than the prefix")
	}
}

// AES takes 16 and 24 bytes too, but an account key never has them.
func TestKeySizeIsChecked(t *testing.T) {
	k := knownValues[0]
	for _, size := range []int{0, 16, 24, 31, 33} {
		key := make([]byte, size)
		if _, err := Seal(key, k.entity, k.id, k.name, k.plaintext); err == nil {
			t.Errorf("Seal took a key of %d bytes", size)
		}
		if _, err := Open(key, k.entity, k.id, k.name, k.v1); err == nil || errors.Is(err, ErrDecrypt) || errors.Is(err, ErrNotCiphertext) {
			t.Errorf("Open with a key of %d bytes: %v", size, err)
		}
	}
}
