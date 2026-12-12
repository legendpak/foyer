package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const tokenSize = 32

var tokenEncoding = base64.RawURLEncoding.Strict()

// newToken returns a random token, and the hash that is stored in its place. A
// fast hash is enough, because the token has 256 random bits.
func newToken() (token string, hash []byte) {
	value := make([]byte, tokenSize)
	_, _ = rand.Read(value) // never fails
	sum := sha256.Sum256(value)
	return tokenEncoding.EncodeToString(value), sum[:]
}

// hashToken hashes a token that came from outside. It reports false if the
// token can't be one of ours.
func hashToken(token string) ([]byte, bool) {
	value, err := tokenEncoding.DecodeString(token)
	if err != nil || len(value) != tokenSize {
		return nil, false
	}
	sum := sha256.Sum256(value)
	return sum[:], true
}
