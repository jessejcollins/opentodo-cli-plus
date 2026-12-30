package e2ee

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const testRecoveryKey = "ZPOD-PYHE-GAWW-OPRY-MP4W-DOCD-LQ3B-SH3N-64YZ-4AYA-ZEPR-VEE5-GGLQ-FERJ"

func TestParseRecoveryKey(t *testing.T) {
	want := unhex("cbdc37e0e4302d673e3863f961b8435c36191f6df7319e0300c91f1a909d3197")
	bare := strings.ReplaceAll(testRecoveryKey, "-", "")
	for _, typed := range []string{
		testRecoveryKey,
		bare,
		strings.ToLower(testRecoveryKey),
		strings.ReplaceAll(testRecoveryKey, "-", " "),
		"  " + strings.ReplaceAll(testRecoveryKey, "-", " - ") + "\t\r\n",
		bare[:28] + "\r\n" + bare[28:],
		"-" + strings.Join(strings.Split(bare, ""), "-") + "-",
		strings.NewReplacer("O", "0", "B", "8").Replace(testRecoveryKey),
	} {
		if got, err := parseRecoveryKey(typed); err != nil || !bytes.Equal(got, want) {
			t.Errorf("parseRecoveryKey(%q) = %x, %v", typed, got, err)
		}
	}
	if got := recoveryKeyText(want); got != bare {
		t.Errorf("recoveryKeyText = %s, want %s", got, bare)
	}
}

func TestParseRecoveryKeyLookAlikes(t *testing.T) {
	want, err := b32.DecodeString("OIB" + strings.Repeat("A", recoveryKeyChars-3))
	if err != nil {
		t.Fatal(err)
	}
	text := recoveryKeyText(want)
	for _, r := range []*strings.Replacer{
		strings.NewReplacer("O", "0"),
		strings.NewReplacer("I", "1"),
		strings.NewReplacer("B", "8"),
		strings.NewReplacer("O", "0", "I", "1", "B", "8"),
	} {
		typed := r.Replace(text)
		if typed == text {
			t.Fatal("nothing to replace")
		}
		if got, err := parseRecoveryKey(typed); err != nil || !bytes.Equal(got, want) {
			t.Errorf("parseRecoveryKey(%q) = %x, %v", typed, got, err)
		}
	}
}

func TestParseRecoveryKeyTypos(t *testing.T) {
	bare := strings.ReplaceAll(testRecoveryKey, "-", "")
	cases := map[string]string{
		"nothing":            "",
		"only dashes":        "----",
		"a missing letter":   bare[1:],
		"a missing group":    bare[:52],
		"a letter too many":  bare + "A",
		"a digit it lacks":   "9" + bare[1:],
		"a sign":             "." + bare[1:],
		"padding":            bare[:55] + "=",
		"a letter not ASCII": "É" + bare[2:], // two bytes, so the length is right
		"a wrong checksum":   bare[:55] + "K",
		"swapped letters":    bare[1:2] + bare[:1] + bare[2:],
		"another letter":     "A" + bare[1:],
		// Q and R differ in a bit that isn't part of the key, so the
		// checksum is still right.
		"unused bits": bare[:51] + "R" + bare[52:],
	}
	for what, typed := range cases {
		if got, err := parseRecoveryKey(typed); !errors.Is(err, ErrRecoveryKeyTypo) {
			t.Errorf("%s: parseRecoveryKey(%q) = %x, %v, want ErrRecoveryKeyTypo", what, typed, got, err)
		}
	}
	if errors.Is(ErrRecoveryKeyTypo, ErrWrongSecret) {
		t.Error("a typo counts as a wrong key")
	}
}
