package vaac

import (
	"context"
	"testing"
	"time"

	"shield/internal/store"
	"shield/internal/testutil"
)

// Against PostGIS: Popocatépetl's ash is stored active; the same advisory
// again writes nothing; its final advisory ends it at the final's issue;
// after that it is left alone, and its stored start never moves.
func TestEventsAgainstStore(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	if err := store.NewSourceRepository(pool).Register(ctx, New(nil, nil, nil).Info()); err != nil {
		t.Fatal(err)
	}
	events := store.NewEventRepository(pool)
	final := parse(t, "final.xml")
	active := parse(t, "santa-maria.xml") // an advisory with ash, moved onto Popocatépetl
	active.Volcano, active.Number, active.Region, active.FileName = final.Volcano, final.Number, final.Region, "FVXX25_20261201_2216"
	active.Issued = final.Issued.Add(-6 * time.Hour)
	next := final.Issued.Add(30 * time.Minute)
	active.NextAdvisory = &next
	now := final.Issued.Add(time.Hour)

	poll := func(advisories ...Advisory) int {
		t.Helper()
		starts, err := events.ActiveStarts(ctx, ID)
		if err != nil {
			t.Fatal(err)
		}
		n, err := events.Upsert(ctx, ID, Events(advisories, starts, now))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	state := func() (status string, started time.Time, ended *time.Time) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status, started_at, ended_at FROM events WHERE source_id = $1 AND source_event_id = $2`,
			ID, final.Number).Scan(&status, &started, &ended); err != nil {
			t.Fatal(err)
		}
		return status, started, ended
	}

	if n := poll(active); n != 1 {
		t.Fatalf("first poll wrote %d", n)
	}
	if st, started, _ := state(); st != "active" || !started.Equal(active.Issued) {
		t.Fatalf("active: %s from %v", st, started)
	}
	if n := poll(active); n != 0 {
		t.Fatalf("unchanged poll wrote %d", n)
	}
	if n := poll(active, final); n != 1 {
		t.Fatalf("final poll wrote %d", n)
	}
	st, started, ended := state()
	if st != "resolved" || ended == nil || !ended.Equal(final.Issued) || !started.Equal(active.Issued) {
		t.Fatalf("final: %s %v–%v", st, started, ended)
	}
	// Ended and no longer stored active: the final alone (the earlier file
	// gone from Horizon) changes nothing.
	if n := poll(final); n != 0 {
		t.Fatalf("after the end, wrote %d", n)
	}
	if _, s2, e2 := state(); !s2.Equal(started) || !e2.Equal(*ended) {
		t.Fatalf("moved: %v–%v", s2, e2)
	}
}
