package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	snapshotsKept = 7
	// Names sort by time.
	snapshotLayout = "foyer-20060102T150405Z.db"
	// A snapshot has this name until it is complete.
	partialSnapshot = "snapshot.tmp"
)

// RunSnapshots writes a consistent copy of the database into the data directory
// every night and keeps the last 7. It returns when ctx ends.
//
// at is the wall-clock time, as the time since midnight in the process's time
// zone: 3*time.Hour is 03:00. A failed snapshot is logged, and the next night
// tries again. A night when Admin isn't running has no snapshot.
func (s *Store) RunSnapshots(ctx context.Context, at time.Duration) error {
	if at < 0 || at >= 24*time.Hour {
		return fmt.Errorf("snapshot time %v isn't within a day", at)
	}
	for {
		next := nextSnapshot(time.Now(), at)
		// Look at the clock every minute, so that setting it or suspending the
		// machine doesn't move the snapshot.
		for wait := time.Until(next); wait > 0; wait = time.Until(next) {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(min(wait, time.Minute)):
			}
		}
		name, err := s.snapshot(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			slog.Error("database snapshot failed", "error", err)
		default:
			slog.Info("database snapshot written", "file", name)
		}
	}
}

// nextSnapshot is the first moment after a time when the clock shows at.
func nextSnapshot(after time.Time, at time.Duration) time.Time {
	year, month, day := after.Date()
	next := time.Date(year, month, day, 0, 0, int(at/time.Second), 0, after.Location())
	if !next.After(after) {
		next = time.Date(year, month, day+1, 0, 0, int(at/time.Second), 0, after.Location())
	}
	return next
}

func (s *Store) snapshot(ctx context.Context) (name string, err error) {
	partial := filepath.Join(s.cfg.Dir, partialSnapshot)
	if err := os.Remove(partial); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	// SQLite fills an empty file, so this one's mode holds.
	file, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // in the data directory
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", partial); err != nil {
		return "", err
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	name = now().Format(snapshotLayout)
	if err := os.Rename(partial, filepath.Join(s.cfg.Dir, name)); err != nil {
		return "", err
	}
	return name, s.pruneSnapshots(name)
}

// pruneSnapshots keeps the new snapshot and the latest of the others. Those dated
// after the new one come from a clock that ran ahead, and are the first to go.
func (s *Store) pruneSnapshots(newest string) error {
	files, err := os.ReadDir(s.cfg.Dir) // sorted by name
	if err != nil {
		return err
	}
	var earlier, later []string
	for _, file := range files {
		name := file.Name()
		if _, err := time.Parse(snapshotLayout, name); err != nil {
			continue
		}
		if name < newest {
			earlier = append(earlier, name)
		} else if name > newest {
			later = append(later, name)
		}
	}
	others := slices.Concat(later, earlier)
	for _, name := range others[:max(len(others)-(snapshotsKept-1), 0)] {
		if err := os.Remove(filepath.Join(s.cfg.Dir, name)); err != nil {
			return err
		}
	}
	return nil
}
