package seal_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/seal"
)

const name = "__Host-test"

func newSealer(t *testing.T, keys ...[32]byte) *seal.Sealer {
	t.Helper()
	s, err := seal.New(keys)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func set(t *testing.T, s *seal.Sealer, value string) *http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	if err := s.SetCookie(w, name, []byte(value), time.Hour); err != nil {
		t.Fatal(err)
	}
	return w.Result().Cookies()[0] //nolint:bodyclose // A recorder's body needs no closing.
}

func read(t *testing.T, s *seal.Sealer, name, value string) (string, error) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.Header.Set("Cookie", name+"="+value)
	got, err := s.ReadCookie(r, name)
	return string(got), err
}

func TestCookie(t *testing.T) {
	t.Parallel()
	s := newSealer(t, [32]byte{1})
	c := set(t, s, "secret")
	if c.Name != name || !c.HttpOnly || !c.Secure || c.Path != "/" || c.Domain != "" ||
		c.SameSite != http.SameSiteLaxMode || c.MaxAge != 3600 {
		t.Errorf("cookie = %v", c)
	}
	if got, err := read(t, s, name, c.Value); err != nil || got != "secret" {
		t.Errorf("ReadCookie = %q, %v", got, err)
	}
	if _, err := read(t, s, "__Host-other", c.Value); err == nil {
		t.Error("read under another name")
	}
}

func TestReadCookieAfterKeyRotation(t *testing.T) {
	t.Parallel()
	old, current := [32]byte{1}, [32]byte{2}
	value := set(t, newSealer(t, old), "secret").Value
	if got, err := read(t, newSealer(t, current, old), name, value); err != nil || got != "secret" {
		t.Errorf("with the old key listed: ReadCookie = %q, %v", got, err)
	}
	if _, err := read(t, newSealer(t, current), name, value); err == nil {
		t.Error("read without its key")
	}
}

func TestReadCookieRefusesChangedValues(t *testing.T) {
	t.Parallel()
	s := newSealer(t, [32]byte{1})
	changed := []byte(set(t, s, "secret").Value)
	if changed[10]++; changed[10] == 'z'+1 {
		changed[10] = 'a'
	}
	for _, value := range []string{"", "short", "not*base64", string(changed)} {
		if _, err := read(t, s, name, value); err == nil {
			t.Errorf("read %q", value)
		}
	}
}

// A browser keeps a cookie of up to 4096 bytes.
func TestSetCookieRefusesLargeValue(t *testing.T) {
	t.Parallel()
	s := newSealer(t, [32]byte{1})
	largest := 0
	for size := 2900; size < 3100; size++ {
		w := httptest.NewRecorder()
		err := s.SetCookie(w, name, []byte(strings.Repeat("a", size)), time.Hour)
		header := w.Header().Get("Set-Cookie")
		switch {
		case err == nil:
			largest = max(largest, len(header))
		case !errors.Is(err, seal.ErrTooLarge) || header != "":
			t.Fatalf("err = %v, Set-Cookie of %d bytes", err, len(header))
		}
	}
	if largest < 4090 || largest > 4096 {
		t.Errorf("the largest cookie is %d bytes", largest)
	}
}

func TestNewRefusesNoKeys(t *testing.T) {
	t.Parallel()
	if _, err := seal.New(nil); err == nil {
		t.Error("New accepted no keys")
	}
}
