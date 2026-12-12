// Package store is Admin's database: Invites, login-code issues, Admin
// sessions and the audit log, in one SQLite file. Only Admin may import it.
//
// A method whose change has an audit event writes the entry in the same
// transaction. Times have a resolution of one second.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

const databaseName = "foyer.db"

// ErrNotFound means there is no such Invite or Admin session. An Admin session
// that has ended counts as not found.
var ErrNotFound = errors.New("not found")

// Config is everything Open needs. Every field is required.
type Config struct {
	// Dir is the data directory. It must exist.
	Dir string
	// EncryptionKeys encrypt the credential columns: 32 bytes each, the
	// current key first, then previous ones that can still decrypt.
	EncryptionKeys [][]byte
	// InviteLifetime is how long a new Invite lasts.
	InviteLifetime time.Duration
	// SessionIdle ends an Admin session that isn't used, and SessionMax ends
	// it however much it is used.
	SessionIdle, SessionMax time.Duration
}

// Store is Admin's database. It is safe for concurrent use.
type Store struct {
	db     *sql.DB
	cfg    Config
	cipher columnCipher
}

// Open opens the database in cfg.Dir, creating it if needed, and runs any new
// migrations.
func Open(ctx context.Context, cfg Config) (*Store, error) {
	for _, d := range []time.Duration{cfg.InviteLifetime, cfg.SessionIdle, cfg.SessionMax} {
		if d < time.Second {
			return nil, errors.New("the Invite lifetime and session limits must be at least a second")
		}
	}
	cipher, err := newColumnCipher(cfg.EncryptionKeys)
	if err != nil {
		return nil, err
	}
	file, err := prepare(cfg.Dir)
	if err != nil {
		return nil, err
	}
	db, err := connect(file)
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		return nil, errors.Join(fmt.Errorf("open %s: %w", file, err), db.Close())
	}
	cfg.Dir = filepath.Dir(file) // absolute from here on
	return &Store{db: db, cfg: cfg, cipher: cipher}, nil
}

// Close closes the database. Stop RunSnapshots first.
func (s *Store) Close() error { return s.db.Close() }

// prepare checks that the data directory is writable and returns the path of
// the database file. If it creates the file, only Admin's own user may read it.
func prepare(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("no data directory")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	// SQLite creates files next to the database, so a writable database file
	// isn't enough.
	probe, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return "", fmt.Errorf("data directory isn't writable: %w", err)
	}
	if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
		return "", fmt.Errorf("data directory isn't writable: %w", err)
	}
	name := filepath.Join(dir, databaseName)
	file, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // the deployer chooses the directory
	if err != nil {
		return "", fmt.Errorf("database isn't writable: %w", err)
	}
	return name, file.Close()
}

func connect(file string) (*sql.DB, error) {
	dsn := url.URL{Scheme: "file", Path: file, RawQuery: url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)"},
		// Take the write lock up front, so no transaction acts on data that
		// changes before it writes.
		"_txlock": {"immediate"},
	}.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// SQLite has one writer at a time. Waiting here is fairer than waiting on
	// its lock.
	db.SetMaxOpenConns(1)
	return db, nil
}

// inTx runs do in a transaction, and commits it if do returns nil. do must use
// only tx: the one connection is taken.
func inTx(ctx context.Context, db *sql.DB, do func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := do(tx); err != nil {
		if rollback := tx.Rollback(); !errors.Is(rollback, sql.ErrTxDone) {
			return errors.Join(err, rollback)
		}
		return err
	}
	return tx.Commit()
}

// foundRow returns ErrNotFound if an update matched nothing.
func foundRow(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// now is the current time as the database stores it.
func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// storedTime scans a time column. NULL is the zero time.
type storedTime struct{ to *time.Time }

func (s storedTime) Scan(value any) error {
	var seconds sql.Null[int64]
	if err := seconds.Scan(value); err != nil {
		return err
	}
	*s.to = time.Time{}
	if seconds.Valid {
		*s.to = time.Unix(seconds.V, 0).UTC()
	}
	return nil
}
