package seal_test

import (
	"testing"

	"github.com/legendpak/foyer/backend/internal/seal"
)

func sealer(t *testing.T, keys ...[32]byte) *seal.Sealer {
	t.Helper()
	s, err := seal.New(keys)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSealedValueOpensOnlyForItsPurpose(t *testing.T) {
	t.Parallel()
	s := sealer(t, [32]byte{1})
	sealed := s.Seal("session", []byte("secret"))
	if got, err := s.Open("session", sealed); err != nil || string(got) != "secret" {
		t.Errorf("Open = %q, %v", got, err)
	}
	if _, err := s.Open("flow", sealed); err == nil {
		t.Error("opened for another purpose")
	}
}

func TestOpenAfterKeyRotation(t *testing.T) {
	t.Parallel()
	old, current := [32]byte{1}, [32]byte{2}
	sealed := sealer(t, old).Seal("session", []byte("secret"))
	if got, err := sealer(t, current, old).Open("session", sealed); err != nil || string(got) != "secret" {
		t.Errorf("with the old key listed: Open = %q, %v", got, err)
	}
	if _, err := sealer(t, current).Open("session", sealed); err == nil {
		t.Error("opened without its key")
	}
}

func TestOpenRefusesChangedValues(t *testing.T) {
	t.Parallel()
	s := sealer(t, [32]byte{1})
	sealed := []byte(s.Seal("session", []byte("secret")))
	sealed[len(sealed)/2] ^= 1
	for _, value := range []string{"", "short", "not base64!", string(sealed)} {
		if _, err := s.Open("session", value); err == nil {
			t.Errorf("opened %q", value)
		}
	}
}

func TestNewRefusesNoKeys(t *testing.T) {
	t.Parallel()
	if _, err := seal.New(nil); err == nil {
		t.Error("New accepted no keys")
	}
}
