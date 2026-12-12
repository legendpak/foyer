package store_test

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/store"
)

func key(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

func config(dir string) store.Config {
	return store.Config{
		Dir:            dir,
		EncryptionKeys: [][]byte{key(1)},
		InviteLifetime: 7 * 24 * time.Hour,
		SessionIdle:    time.Hour,
		SessionMax:     12 * time.Hour,
	}
}

func open(t *testing.T, cfg store.Config) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

// raw opens the store's file behind its back, to damage it or to check what
// the database itself allows.
func raw(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "foyer.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestOpenKeepsDataAcrossRestarts(t *testing.T) {
	t.Parallel()
	// Characters that mean something in a SQLite URI must not change the path.
	dir := filepath.Join(t.TempDir(), "a b?c%20#d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	first, err := store.Open(t.Context(), config(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := first.RecordAudit(t.Context(), store.AuditEntry{ActorKind: store.ActorSystem, Event: store.EventAdminSignInRefused}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, "foyer.db"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("database mode is %v, want 0600", info.Mode().Perm())
	}
	entries, err := open(t, config(dir)).AuditLog(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("%d audit entries after reopening, want 1", len(entries))
	}
}

func TestOpenRefuses(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		change func(*testing.T, *store.Config)
		want   string
	}{
		"no keys": {
			func(_ *testing.T, cfg *store.Config) { cfg.EncryptionKeys = nil },
			"no encryption keys",
		},
		"short previous key": {
			func(_ *testing.T, cfg *store.Config) { cfg.EncryptionKeys = [][]byte{key(1), key(2)[:31]} },
			"encryption key 2 is 31 bytes",
		},
		"missing data directory": {
			func(_ *testing.T, cfg *store.Config) { cfg.Dir = filepath.Join(cfg.Dir, "missing") },
			"isn't writable",
		},
		"no data directory": {
			func(_ *testing.T, cfg *store.Config) { cfg.Dir = "" },
			"no data directory",
		},
		"read-only data directory": {
			func(t *testing.T, cfg *store.Config) {
				if os.Geteuid() == 0 {
					t.Skip("root can write to any directory")
				}
				open(t, *cfg)
				if err := os.Chmod(cfg.Dir, 0o500); err != nil { //nolint:gosec // a directory needs its execute bit
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(cfg.Dir, 0o700) }) //nolint:gosec // as above
			},
			"isn't writable",
		},
		"newer schema": {
			func(t *testing.T, cfg *store.Config) {
				open(t, *cfg)
				exec(t, raw(t, cfg.Dir), "PRAGMA user_version = 9999")
			},
			"schema version 9999 is newer",
		},
		"no Invite lifetime": {
			func(_ *testing.T, cfg *store.Config) { cfg.InviteLifetime = 0 },
			"must be at least a second",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := config(t.TempDir())
			test.change(t, &cfg)
			s, err := store.Open(t.Context(), cfg)
			if err == nil {
				_ = s.Close()
				t.Fatal("opened")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q doesn't say %q", err, test.want)
			}
		})
	}
}
