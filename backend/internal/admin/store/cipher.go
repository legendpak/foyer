package store

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
)

const keySize = 32

// ErrDecrypt means no configured key decrypts a stored credential: its key is
// gone from the list, or the value was changed or moved to another row.
var ErrDecrypt = errors.New("can't decrypt a stored credential")

// columnCipher encrypts credential columns. Every credential column must use
// it.
type columnCipher struct {
	keys []cipher.AEAD // the first one encrypts
}

func newColumnCipher(keys [][]byte) (columnCipher, error) {
	if len(keys) == 0 {
		return columnCipher{}, errors.New("no encryption keys")
	}
	var c columnCipher
	for i, key := range keys {
		if len(key) != keySize {
			return columnCipher{}, fmt.Errorf("encryption key %d is %d bytes, want %d", i+1, len(key), keySize)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return columnCipher{}, err
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return columnCipher{}, err
		}
		c.keys = append(c.keys, aead)
	}
	return c, nil
}

// place is where an encrypted value lives. A value decrypts only in the place
// it was encrypted for.
type place struct {
	column string // "table.column", a constant
	row    []byte // the row's primary key
}

func (p place) associatedData() []byte { return append([]byte(p.column+"\x00"), p.row...) }

func (c columnCipher) encrypt(value string, at place) []byte {
	return c.keys[0].Seal(nil, nil, []byte(value), at.associatedData()) //nolint:gosec // the nil nonce is the mode's: it adds a random one
}

func (c columnCipher) decrypt(sealed []byte, at place) (string, error) {
	for _, key := range c.keys {
		if value, err := key.Open(nil, nil, sealed, at.associatedData()); err == nil {
			return string(value), nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrDecrypt, at.column)
}
