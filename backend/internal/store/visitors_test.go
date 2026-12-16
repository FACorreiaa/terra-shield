package store_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"shield/internal/store"
	"shield/internal/testutil"
)

// The visitor count (ADR 42): one salt per day whoever writes first, a
// mark counted once, totals summed over the window, and salts and marks
// gone once their day is over while the totals stay.
func TestVisitors(t *testing.T) {
	repo := store.NewVisitorRepository(testutil.DB(t))
	ctx := context.Background()
	d1 := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	d2 := d1.Add(24 * time.Hour)

	first, err := repo.Salt(ctx, d1.Add(3*time.Hour), []byte("salt-a"))
	if err != nil || !bytes.Equal(first, []byte("salt-a")) {
		t.Fatalf("first salt %q %v", first, err)
	}
	if again, err := repo.Salt(ctx, d1.Add(20*time.Hour), []byte("salt-b")); err != nil || !bytes.Equal(again, first) {
		t.Fatalf("same day gave %q %v, want the first salt", again, err)
	}
	if other, err := repo.Salt(ctx, d2, []byte("salt-c")); err != nil || !bytes.Equal(other, []byte("salt-c")) {
		t.Fatalf("next day %q %v", other, err)
	}

	mark := func(day time.Time, m string, want bool) {
		t.Helper()
		if got, err := repo.Mark(ctx, day, []byte(m)); err != nil || got != want {
			t.Fatalf("mark %s on %s = %v %v, want %v", m, day.Format(time.DateOnly), got, err, want)
		}
	}
	mark(d1, "x", true)
	mark(d1, "x", false)
	mark(d1, "y", true)
	mark(d2, "x", true) // a new day counts the same browser again

	visits := func(since time.Time, want int64) {
		t.Helper()
		if n, err := repo.Visits(ctx, since); err != nil || n != want {
			t.Fatalf("visits since %s = %d %v, want %d", since.Format(time.DateOnly), n, err, want)
		}
	}
	visits(d1, 3)
	visits(d2, 1)
	visits(d2.Add(24*time.Hour), 0)

	if n, err := repo.PurgeVisitorKeys(ctx, d2.Add(5*time.Hour)); err != nil || n != 3 {
		t.Fatalf("purge removed %d %v, want d1's salt and two marks", n, err)
	}
	visits(d1, 3)
	mark(d2, "x", false) // today's marks stay
	if salt, err := repo.Salt(ctx, d2, []byte("salt-d")); err != nil || !bytes.Equal(salt, []byte("salt-c")) {
		t.Fatalf("today's salt after purge %q %v", salt, err)
	}
}
