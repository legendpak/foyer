package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// migrationFiles are numbered from 0001 without gaps and never change once
// released. PRAGMA user_version holds the number of the last one that ran.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// ErrNewerSchema means a newer version of Admin has already migrated the
// database.
var ErrNewerSchema = errors.New("database schema is newer than this version of Admin")

// migrate runs the migrations the database hasn't had yet, each in its own
// transaction.
func migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return err
	}
	for i, name := range names {
		if !strings.HasPrefix(path.Base(name), fmt.Sprintf("%04d_", i+1)) {
			return fmt.Errorf("migration %d has the name %s", i+1, name)
		}
	}

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read the schema version: %w", err)
	}
	if version > len(names) {
		return fmt.Errorf("%w: schema version %d is newer than %d", ErrNewerSchema, version, len(names))
	}
	for i := version; i < len(names); i++ {
		script, err := fs.ReadFile(files, names[i])
		if err != nil {
			return err
		}
		// PRAGMA takes no parameters.
		script = fmt.Appendf(script, "\nPRAGMA user_version = %d;", i+1)
		err = inTx(ctx, db, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, string(script))
			return err
		})
		if err != nil {
			return fmt.Errorf("run %s: %w", names[i], err)
		}
	}
	return nil
}
