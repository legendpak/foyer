package store_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/legendpak/foyer/backend/internal/admin/store"
)

// snapshots lists the snapshot files, oldest first.
func snapshots(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "foyer-*"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, path := range paths {
		names = append(names, filepath.Base(path))
	}
	return names
}

// startSnapshots runs the nightly snapshots until the test ends.
func startSnapshots(t *testing.T, s *store.Store, at time.Duration) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.RunSnapshots(ctx, at) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

// sleepUntil moves the fake clock to a local wall-clock time.
func sleepUntil(day, hour, minute int) {
	time.Sleep(time.Until(time.Date(2000, 1, day, hour, minute, 0, 0, time.Local)))
	synctest.Wait()
}

func snapshotName(day, hour, minute int) string {
	return "foyer-" + time.Date(2000, 1, day, hour, minute, 0, 0, time.Local).UTC().Format("20060102T150405Z") + ".db"
}

func TestSnapshotsRunAtTheConfiguredTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := open(t, config(dir))
		sleepUntil(2, 12, 0)
		_, token := issue(t, s, "alice")
		startSnapshots(t, s, 2*time.Hour+30*time.Minute)

		sleepUntil(3, 2, 29)
		if got := snapshots(t, dir); len(got) != 0 {
			t.Fatalf("early snapshots %v", got)
		}
		sleepUntil(3, 2, 31)
		if got, want := snapshots(t, dir), []string{snapshotName(3, 2, 30)}; !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		issue(t, s, "bob") // after the snapshot

		// Restore it: the file opens as a database and holds what was there.
		path := filepath.Join(dir, snapshotName(3, 2, 30))
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("snapshot file is %v, %v; want mode 0600", info, err)
		}
		content, err := os.ReadFile(path) //nolint:gosec // a file in the test's own directory
		if err != nil {
			t.Fatal(err)
		}
		restored := t.TempDir()
		if err := os.WriteFile(filepath.Join(restored, "foyer.db"), content, 0o600); err != nil { //nolint:gosec // both paths are the test's own
			t.Fatal(err)
		}
		var check string
		if err := raw(t, restored).QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
			t.Errorf("integrity check: %s, %v", check, err)
		}
		copied := open(t, config(restored))
		byToken(t, copied, token)
		if invites, err := copied.Invites(t.Context()); err != nil || len(invites) != 1 {
			t.Errorf("snapshot holds %d Invites, %v; want 1", len(invites), err)
		}
	})
}

func TestOnlyTheLastSevenSnapshotsAreKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := open(t, config(dir))
		// Files the store didn't make aren't its to delete.
		for _, name := range []string{"foyer-before-upgrade.db", "notes.txt"} {
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		sleepUntil(2, 12, 0)
		startSnapshots(t, s, 3*time.Hour)
		sleepUntil(12, 12, 0) // ten nights

		var want []string
		for day := 6; day <= 12; day++ {
			want = append(want, snapshotName(day, 3, 0))
		}
		want = append(want, "foyer-before-upgrade.db")
		if got := snapshots(t, dir); !slices.Equal(got, want) {
			t.Errorf("kept %v\nwant %v", got, want)
		}
		if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
			t.Error(err)
		}
	})
}

// TestNewSnapshotsReplaceFutureDatedOnes covers a clock that once ran ahead.
func TestNewSnapshotsReplaceFutureDatedOnes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := open(t, config(dir))
		var want []string
		for day := 21; day <= 27; day++ {
			name := snapshotName(day, 3, 0)
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			want = append(want, name)
		}
		sleepUntil(2, 12, 0)
		startSnapshots(t, s, 3*time.Hour)
		sleepUntil(4, 12, 0) // two nights
		want = append([]string{snapshotName(3, 3, 0), snapshotName(4, 3, 0)}, want[2:]...)
		if got := snapshots(t, dir); !slices.Equal(got, want) {
			t.Errorf("kept %v\nwant %v", got, want)
		}
	})
}

// TestSnapshotsRecover covers a night that failed, and a file left over from a
// snapshot that was cut off.
func TestSnapshotsRecover(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := open(t, config(dir))
		partial := filepath.Join(dir, "snapshot.tmp")
		// A directory in the way can't be replaced, so this night fails.
		if err := os.MkdirAll(filepath.Join(partial, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
		sleepUntil(2, 12, 0)
		startSnapshots(t, s, 3*time.Hour)
		sleepUntil(3, 12, 0)
		if got := snapshots(t, dir); len(got) != 0 {
			t.Fatalf("snapshots %v, want none", got)
		}

		if err := os.RemoveAll(partial); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(partial, []byte("half a database"), 0o600); err != nil {
			t.Fatal(err)
		}
		sleepUntil(4, 12, 0)
		if got, want := snapshots(t, dir), []string{snapshotName(4, 3, 0)}; !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if _, err := os.Stat(partial); !os.IsNotExist(err) {
			t.Errorf("the temporary file is still there: %v", err)
		}
	})
}

func TestSnapshotsRefuseAnImpossibleTime(t *testing.T) {
	t.Parallel()
	s := open(t, config(t.TempDir()))
	for _, at := range []time.Duration{-time.Minute, 24 * time.Hour} {
		if err := s.RunSnapshots(t.Context(), at); err == nil {
			t.Errorf("accepted %v", at)
		}
	}
}
