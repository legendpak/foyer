package store

import (
	"testing"
	"time"
	_ "time/tzdata" // the test must not depend on the machine's zones
)

func TestNextSnapshotAcrossClockChanges(t *testing.T) {
	t.Parallel()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct{ after, want time.Time }{
		"later today": {
			time.Date(2026, 1, 5, 1, 0, 0, 0, berlin), time.Date(2026, 1, 5, 3, 0, 0, 0, berlin),
		},
		"exactly at the time": {
			time.Date(2026, 1, 5, 3, 0, 0, 0, berlin), time.Date(2026, 1, 6, 3, 0, 0, 0, berlin),
		},
		"a 23-hour day": {
			time.Date(2026, 3, 28, 12, 0, 0, 0, berlin), time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC),
		},
		"a 25-hour day": {
			time.Date(2026, 10, 24, 12, 0, 0, 0, berlin), time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC),
		},
		"the end of a month": {
			time.Date(2026, 1, 31, 12, 0, 0, 0, berlin), time.Date(2026, 2, 1, 3, 0, 0, 0, berlin),
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := nextSnapshot(test.after, 3*time.Hour); !got.Equal(test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}
