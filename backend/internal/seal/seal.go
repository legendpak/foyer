// Package seal keeps values in cookies that only Foyer can read or change.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"net/http"
	"time"
)

// maxCookie is the size every browser accepts for a cookie with its name and
// attributes. A browser silently ignores a larger one.
const maxCookie = 4096

// ErrTooLarge means that a browser might not keep the cookie.
var ErrTooLarge = errors.New("seal: the value is too large for a cookie")

// Sealer seals cookies with AES-256-GCM. It is safe for concurrent use.
type Sealer struct {
	aeads []cipher.AEAD // the current key's first
}

// New returns a Sealer that seals with the first key and opens with any of
// them, so that a key can be rotated without losing the cookies it sealed.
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

// SetCookie sets a cookie that holds value. name must have the __Host- prefix.
// If it returns ErrTooLarge it has set nothing.
func (s *Sealer) SetCookie(w http.ResponseWriter, name string, value []byte, lifetime time.Duration) error {
	sealed := s.aeads[0].Seal(nil, nil, value, []byte(name)) //nolint:gosec // The nil nonce is the mode's: it adds a random one.
	cookie := newCookie(name, base64.RawURLEncoding.EncodeToString(sealed), int(lifetime.Seconds()))
	if len(cookie.String()) > maxCookie {
		return ErrTooLarge
	}
	http.SetCookie(w, cookie)
	return nil
}

// ReadCookie returns the value SetCookie put in the cookie with the same name.
func (s *Sealer) ReadCookie(r *http.Request, name string) ([]byte, error) {
	cookie, err := r.Cookie(name)
	if err != nil {
		return nil, err
	}
	sealed, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return nil, errors.New("seal: not a sealed value")
	}
	for _, aead := range s.aeads {
		if value, err := aead.Open(nil, nil, sealed, []byte(name)); err == nil {
			return value, nil
		}
	}
	return nil, errors.New("seal: no key opens this value")
}

// ClearCookie makes the browser drop the cookie.
func ClearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, newCookie(name, "", -1))
}

func newCookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode, // sent on the way back from the identity provider
	}
}
