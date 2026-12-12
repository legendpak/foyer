// Package seal encrypts and authenticates the values Foyer keeps in cookies.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
)

// Sealer seals values with AES-256-GCM. It is safe for concurrent use.
type Sealer struct {
	aeads []cipher.AEAD // the current key's first
}

// New returns a Sealer that seals with the first key and opens with any of
// them, so that a key can be rotated without losing the values it sealed.
func New(keys [][32]byte) (*Sealer, error) {
	if len(keys) == 0 {
		return nil, errors.New("seal: no keys")
	}
	s := &Sealer{}
	for _, key := range keys {
		block, err := aes.NewCipher(key[:])
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, err
		}
		s.aeads = append(s.aeads, aead)
	}
	return s, nil
}

// Seal returns value sealed for purpose, in characters a cookie can hold.
func (s *Sealer) Seal(purpose string, value []byte) string {
	sealed := s.aeads[0].Seal(nil, nil, value, []byte(purpose)) //nolint:gosec // The nil nonce is the mode's: it adds a random one.
	return base64.RawURLEncoding.EncodeToString(sealed)
}

// Open returns the value that Seal sealed for the same purpose.
func (s *Sealer) Open(purpose, sealed string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return nil, errors.New("seal: not a sealed value")
	}
	for _, aead := range s.aeads {
		if value, err := aead.Open(nil, nil, raw, []byte(purpose)); err == nil {
			return value, nil
		}
	}
	return nil, errors.New("seal: no key opens this value")
}
