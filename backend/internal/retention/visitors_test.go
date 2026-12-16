package retention

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

type fakeVisitorStore struct{ before time.Time }

func (f *fakeVisitorStore) PurgeVisitorKeys(_ context.Context, before time.Time) (int, error) {
	f.before = before
	return 2, nil
}

// Salts and marks go once their UTC day is over, whatever the local zone.
func TestVisitorTaskPurgesBeforeToday(t *testing.T) {
	s := &fakeVisitorStore{}
	task := NewVisitors(s, slog.New(slog.DiscardHandler))
	task.now = func() time.Time { return time.Date(2026, 12, 16, 1, 30, 0, 0, time.FixedZone("UTC+3", 3*3600)) }
	if err := task.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC); !s.before.Equal(want) {
		t.Fatalf("purged before %v, want %v", s.before, want)
	}
}
