package store

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func openRaw(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func schema(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var objects []string
	for rows.Next() {
		var object string
		if err := rows.Scan(&object); err != nil {
			t.Fatal(err)
		}
		objects = append(objects, object)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return objects
}

func version(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestMigrateFromEachEarlierVersion covers the embedded migrations, including
// ones added later: a database left at any version ends with today's schema. It
// doesn't check rows: a migration that rewrites a table needs its own test.
func TestMigrateFromEachEarlierVersion(t *testing.T) {
	t.Parallel()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	fresh := openRaw(t)
	if err := migrate(t.Context(), fresh, migrationFiles); err != nil {
		t.Fatal(err)
	}
	want := schema(t, fresh)

	for start := range len(names) + 1 {
		earlier := fstest.MapFS{}
		for _, name := range names[:start] {
			script, err := os.ReadFile(name) //nolint:gosec // one of this package's own files
			if err != nil {
				t.Fatal(err)
			}
			earlier[name] = &fstest.MapFile{Data: script}
		}
		db := openRaw(t)
		if err := migrate(t.Context(), db, earlier); err != nil {
			t.Fatal(err)
		}
		if got := version(t, db); got != start {
			t.Fatalf("at version %d, want %d", got, start)
		}
		if err := migrate(t.Context(), db, migrationFiles); err != nil {
			t.Fatalf("from version %d: %v", start, err)
		}
		if got := version(t, db); got != len(names) {
			t.Errorf("from version %d: at version %d, want %d", start, got, len(names))
		}
		if got := schema(t, db); !slices.Equal(got, want) {
			t.Errorf("from version %d: schema\n%q\nwant\n%q", start, got, want)
		}
	}
}

func TestMigrateStopsAtTheFailingMigration(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"migrations/0001_a.sql": {Data: []byte("CREATE TABLE a (x); INSERT INTO a VALUES (1);")},
		"migrations/0002_b.sql": {Data: []byte("CREATE TABLE b (x); INSERT INTO missing VALUES (1);")},
	}
	db := openRaw(t)
	if err := migrate(t.Context(), db, files); err == nil {
		t.Fatal("a broken migration passed")
	}
	if got := version(t, db); got != 1 {
		t.Errorf("at version %d, want 1", got)
	}
	if got := schema(t, db); len(got) != 1 {
		t.Errorf("the failing migration left %q", got)
	}

	// Once fixed, it continues without running the first one again.
	files["migrations/0002_b.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE b (x);")}
	if err := migrate(t.Context(), db, files); err != nil {
		t.Fatal(err)
	}
	if got := version(t, db); got != 2 {
		t.Errorf("at version %d, want 2", got)
	}
}

func TestMigrateRefusesNewerSchema(t *testing.T) {
	t.Parallel()
	db := openRaw(t)
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{"migrations/0001_a.sql": {Data: []byte("CREATE TABLE a (x);")}}
	if err := migrate(t.Context(), db, files); !errors.Is(err, ErrNewerSchema) {
		t.Errorf("got %v, want ErrNewerSchema", err)
	}
	if got := schema(t, db); len(got) != 0 {
		t.Errorf("the refused migration left %q", got)
	}
}

func TestMigrateRefusesMisnumberedFiles(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"migrations/0002_gap.sql", "migrations/unnumbered.sql"} {
		files := fstest.MapFS{name: {Data: []byte("CREATE TABLE a (x);")}}
		if err := migrate(t.Context(), openRaw(t), files); err == nil {
			t.Errorf("ran %s as the first migration", name)
		}
	}
}
