package e2ee

import (
	"bytes"
	"errors"
	"testing"
)

func TestKeyWrapRFCVectors(t *testing.T) {
	kek := unhex("000102030405060708090A0B0C0D0E0F101112131415161718191A1B1C1D1E1F")
	for _, c := range []struct {
		section           string
		kek, key, wrapped []byte
	}{
		{"4.1", kek[:16], unhex("00112233445566778899AABBCCDDEEFF"),
			unhex("1FA68B0A8112B447AEF34BD8FB5A7B829D3E862371D2CFE5")},
		{"4.6", kek, unhex("00112233445566778899AABBCCDDEEFF000102030405060708090A0B0C0D0E0F"),
			unhex("28C9F404C4B810F4CBCCB35CFB87F8263F5786E2D80ED326CBC7F0E71A99F43BFB988B9B7A02DD21")},
	} {
		key, wrapped := bytes.Clone(c.key), bytes.Clone(c.wrapped)
		if got, err := wrapKey(c.kek, key); err != nil || !bytes.Equal(got, c.wrapped) {
			t.Errorf("section %s: wrapKey = %x, %v, want %x", c.section, got, err, c.wrapped)
		}
		if got, err := unwrapKey(c.kek, wrapped); err != nil || !bytes.Equal(got, c.key) {
			t.Errorf("section %s: unwrapKey = %x, %v, want %x", c.section, got, err, c.key)
		}
		if !bytes.Equal(key, c.key) || !bytes.Equal(wrapped, c.wrapped) {
			t.Errorf("section %s: the input was changed", c.section)
		}
	}
}

func TestUnwrapKeyChecksIntegrity(t *testing.T) {
	kek := bytes.Repeat([]byte{7}, 32)
	wrapped, err := wrapKey(kek, testKey)
	if err != nil {
		t.Fatal(err)
	}
	for i := range wrapped {
		changed := bytes.Clone(wrapped)
		changed[i] ^= 1
		if got, err := unwrapKey(kek, changed); !errors.Is(err, ErrWrongSecret) || got != nil {
			t.Errorf("byte %d changed: unwrapKey = %x, %v, want ErrWrongSecret", i, got, err)
		}
	}
	kek[0] ^= 1
	if got, err := unwrapKey(kek, wrapped); !errors.Is(err, ErrWrongSecret) || got != nil {
		t.Errorf("another wrapping key: unwrapKey = %x, %v, want ErrWrongSecret", got, err)
	}
}

func TestKeyWrapSizes(t *testing.T) {
	kek := make([]byte, 32)
	for _, size := range []int{0, 8, 15, 17, 31} {
		if _, err := wrapKey(kek, make([]byte, size)); err == nil {
			t.Errorf("wrapKey took a key of %d bytes", size)
		}
	}
	for _, size := range []int{0, 8, 16, 23, 25, 39} {
		if _, err := unwrapKey(kek, make([]byte, size)); err == nil || errors.Is(err, ErrWrongSecret) {
			t.Errorf("unwrapKey of %d bytes: %v", size, err)
		}
	}
}
