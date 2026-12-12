package store

import (
	"errors"
	"os"
	"testing"
	"time"
	_ "time/tzdata" // the tests must not depend on the machine's zones
)

// TestMain runs the tests away from UTC, so a wall-clock time taken in the
// wrong zone fails everywhere.
func TestMain(m *testing.M) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	time.Local = zone
	os.Exit(m.Run())
}

func TestConnectionSettings(t *testing.T) {
	t.Parallel()
	s, err := Open(t.Context(), Config{
		Dir: t.TempDir(), EncryptionKeys: [][]byte{make([]byte, keySize)},
		InviteLifetime: time.Hour, SessionIdle: time.Hour, SessionMax: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for pragma, want := range map[string]string{"journal_mode": "wal", "foreign_keys": "1"} {
		var got string
		if err := s.db.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got); err != nil || got != want {
			t.Errorf("%s is %q, %v; want %q", pragma, got, err, want)
		}
	}
}

func TestEncryptedValueIsBoundToItsColumn(t *testing.T) {
	t.Parallel()
	c, err := newColumnCipher([][]byte{make([]byte, keySize)})
	if err != nil {
		t.Fatal(err)
	}
	home := place{column: "a.x", row: []byte("row")}
	sealed := c.encrypt("secret", home)
	if got, err := c.decrypt(sealed, home); err != nil || got != "secret" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := c.decrypt(sealed, place{column: "a.y", row: home.row}); !errors.Is(err, ErrDecrypt) {
		t.Errorf("in another column: got %v, want ErrDecrypt", err)
	}
}
