package e2ee

import (
	"bytes"
	"crypto/aes"
	"crypto/subtle"
	"encoding/binary"
	"errors"
)

// AES Key Wrap, as RFC 3394 defines it. It works on registers of 8 bytes, and
// a wrapped key is one register longer than the key.
const (
	registerSize = 8
	wrapRounds   = 6
)

// wrapCheck is the RFC's default initial value. Unwrapping gives it back only
// when the wrapping key is right and the wrapped key is intact.
var wrapCheck = bytes.Repeat([]byte{0xA6}, registerSize)

// wrapKey encrypts key under the wrapping key kek.
func wrapKey(kek, key []byte) ([]byte, error) {
	if len(key) < 2*registerSize || len(key)%registerSize != 0 {
		return nil, errors.New("a key to wrap must be 16 bytes or longer, in steps of 8")
	}
	cipher, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	// The first half of block is the register that the RFC calls A.
	var block [aes.BlockSize]byte
	copy(block[:registerSize], wrapCheck)
	registers := bytes.Clone(key)
	n := len(registers) / registerSize
	for step := 1; step <= wrapRounds*n; step++ {
		register := registerAt(registers, step)
		copy(block[registerSize:], register)
		cipher.Encrypt(block[:], block[:])
		mixStep(&block, step)
		copy(register, block[registerSize:])
	}
	return append(bytes.Clone(block[:registerSize]), registers...), nil
}

// unwrapKey decrypts a key that wrapKey wrapped under kek. It returns
// ErrWrongSecret when the integrity check fails: kek isn't the wrapping key,
// or the wrapped key was changed.
func unwrapKey(kek, wrapped []byte) ([]byte, error) {
	if len(wrapped) < 3*registerSize || len(wrapped)%registerSize != 0 {
		return nil, errors.New("a wrapped key must be 24 bytes or longer, in steps of 8")
	}
	cipher, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	var block [aes.BlockSize]byte
	copy(block[:registerSize], wrapped)
	registers := bytes.Clone(wrapped[registerSize:])
	n := len(registers) / registerSize
	for step := wrapRounds * n; step >= 1; step-- {
		register := registerAt(registers, step)
		mixStep(&block, step)
		copy(block[registerSize:], register)
		cipher.Decrypt(block[:], block[:])
		copy(register, block[registerSize:])
	}
	if subtle.ConstantTimeCompare(block[:registerSize], wrapCheck) != 1 {
		return nil, ErrWrongSecret
	}
	return registers, nil
}

// registerAt is the register that a step works on. Steps count from 1 and go
// through all registers once in every round.
func registerAt(registers []byte, step int) []byte {
	start := (step - 1) * registerSize % len(registers)
	return registers[start : start+registerSize]
}

// mixStep mixes the number of the step into the first half of block.
func mixStep(block *[aes.BlockSize]byte, step int) {
	a := block[:registerSize]
	binary.BigEndian.PutUint64(a, binary.BigEndian.Uint64(a)^uint64(step))
}
