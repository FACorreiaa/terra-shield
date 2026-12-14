package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

// Replay (ADR 39): the list as Shield showed it at a past minute. A quake
// arrives minor at t0, is revised severe at t2 and ends at t3; another
// arrives at t2; a row with no first sighting (stored before migration
// 00017) never shows; a conflict shows only when named.
func TestEventReplay(t *testing.T) {
	pool := testutil.DB(t)
	seedWorld(t, pool)
	ctx := context.Background()
	repo := store.NewEventRepository(pool)
	t0 := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	t1, t2, t3 := t0.Add(time.Hour), t0.Add(2*time.Hour), t0.Add(3*time.Hour)

	upsert := func(events ...domain.Event) {
		t.Helper()
		if _, err := repo.Upsert(ctx, "test", events); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	firstSeen := func(id string, at *time.Time) {
		exec(`UPDATE events SET first_seen_at = $2 WHERE source_event_id = $1`, id, at)
	}
	// lastRevisionAt moves the event's newest revision to at.
	lastRevisionAt := func(id string, at time.Time) {
		exec(`UPDATE event_revisions SET at = $2 WHERE id = (
			SELECT max(r.id) FROM event_revisions r JOIN events e ON e.id = r.event_id WHERE e.source_event_id = $1)`, id, at)
	}

	a := quake("a", 10, 45, 4, t0)
	legacy := quake("legacy", 11, 45, 4, t0)
	clash := quake("clash", 12, 45, 0, t0)
	clash.Type = domain.TypeConflict
	if first, err := repo.FirstSeen(ctx); err != nil || !first.IsZero() {
		t.Fatalf("first seen with no events: %v %v", first, err)
	}
	upsert(a, legacy, clash)
	firstSeen("a", &t0)
	firstSeen("legacy", nil)
	firstSeen("clash", &t0)

	b := quake("b", 13, 45, 4, t2)
	upsert(b)
	firstSeen("b", &t2)
	if first, err := repo.FirstSeen(ctx); err != nil || !first.Equal(t0) {
		t.Fatalf("first seen %v %v, want %v", first, err, t0)
	}

	a.Severity, a.SourceSeverity, a.UpdatedAt = "severe", "M6", t2
	upsert(a)
	lastRevisionAt("a", t2)
	a.Status, a.EndedAt, a.UpdatedAt = domain.StatusResolved, &t3, t3
	upsert(a)
	lastRevisionAt("a", t3)

	replay := func(at time.Time, types ...domain.EventType) map[string]domain.EventRecord {
		t.Helper()
		if types == nil {
			types = domain.HazardTypes()
		}
		recs, _, err := repo.List(ctx, domain.EventQuery{
			AsOf: &at, Statuses: []domain.Status{domain.StatusActive}, Types: types, Limit: 50,
		})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]domain.EventRecord{}
		for i := range recs {
			out[recs[i].SourceEventID] = recs[i]
		}
		return out
	}
	keys := func(m map[string]domain.EventRecord) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}

	at1 := replay(t1)
	if got := keys(at1); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("at t1: %v", got)
	}
	if r := at1["a"]; r.Severity != "minor" || r.SourceSeverity != "M" || r.Status != domain.StatusActive ||
		r.EndedAt != nil || !r.UpdatedAt.Equal(t0) {
		t.Fatalf("a at t1: %s %q %s ended %v updated %v", r.Severity, r.SourceSeverity, r.Status, r.EndedAt, r.UpdatedAt)
	}

	at2 := replay(t2.Add(time.Minute))
	if got := keys(at2); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("at t2: %v", got)
	}
	if r := at2["a"]; r.Severity != "severe" || r.SourceSeverity != "M6" || !r.UpdatedAt.Equal(t2) || r.EndedAt != nil {
		t.Fatalf("a at t2: %s %q updated %v ended %v", r.Severity, r.SourceSeverity, r.UpdatedAt, r.EndedAt)
	}

	if got := keys(replay(t3.Add(time.Minute))); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("after the end: %v", got)
	}
	// Resolved at t3 shows when asked for: ended then, as stored.
	at, err := time.Parse(time.RFC3339, "2026-11-20T03:01:00Z")
	if err != nil {
		t.Fatal(err)
	}
	recs, _, err := repo.List(ctx, domain.EventQuery{AsOf: &at, Statuses: []domain.Status{domain.StatusResolved}, Limit: 50})
	if err != nil || len(recs) != 1 || recs[0].SourceEventID != "a" || recs[0].EndedAt == nil || !recs[0].EndedAt.Equal(t3) {
		t.Fatalf("resolved at t3: %v %v", ids(recs), err)
	}
	// A conflict only when named; the legacy row never.
	if got := keys(replay(t1, domain.TypeConflict)); !slices.Equal(got, []string{"clash"}) {
		t.Fatalf("conflicts at t1: %v", got)
	}
	if _, ok := replay(t1, domain.TypeEarthquake)["legacy"]; ok {
		t.Fatal("a row with no first sighting replayed")
	}
}

// Replay of the histories first_seen_at does not hold, and the list's
// spatial filters and map shapes over the replay source.
func TestEventReplayHistories(t *testing.T) {
	pool := testutil.DB(t)
	seedWorld(t, pool)
	ctx := context.Background()
	repo := store.NewEventRepository(pool)
	t0 := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	t1, t2 := t0.Add(time.Hour), t0.Add(2*time.Hour)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	upsert := func(events ...domain.Event) {
		t.Helper()
		if _, err := repo.Upsert(ctx, "test", events); err != nil {
			t.Fatal(err)
		}
	}
	lastRevisionAt := func(id string, at time.Time) {
		exec(`UPDATE event_revisions SET at = $2 WHERE id = (
			SELECT max(r.id) FROM event_revisions r JOIN events e ON e.id = r.event_id WHERE e.source_event_id = $1)`, id, at)
	}

	pt := quake("pt", -8, 39, 4, t0)
	s1 := quake("s1", 10, 45, 4, t0)
	upsert(pt, s1)
	exec(`UPDATE events SET first_seen_at = $1 WHERE source_event_id IN ('pt', 's1')`, t0)

	// re arrived ended (no first sighting) and was reopened at t1.
	re := quake("re", 11, 45, 4, t0)
	re.Status, re.EndedAt = domain.StatusResolved, &t0
	upsert(re)
	re.Status, re.EndedAt = domain.StatusActive, nil
	upsert(re)
	lastRevisionAt("re", t1)

	// s1's next version arrived ended at t2: the warning ended with it.
	s2 := quake("s2", 10, 45, 4, t2)
	s2.Status, s2.EndedAt, s2.Supersedes = domain.StatusResolved, &t2, []string{"s1"}
	upsert(s2)
	if _, err := repo.Delete(ctx, "test", []string{"s1"}); err != nil {
		t.Fatal(err)
	}
	lastRevisionAt("s2", t2)

	list := func(q domain.EventQuery) []string {
		t.Helper()
		q.Statuses, q.Types, q.Limit = []domain.Status{domain.StatusActive}, domain.HazardTypes(), 50
		recs, _, err := repo.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for i := range recs {
			if recs[i].EndedAt != nil {
				t.Errorf("%s ended %v at %v", recs[i].SourceEventID, recs[i].EndedAt, q.AsOf)
			}
		}
		got := ids(recs)
		slices.Sort(got)
		return got
	}
	at := func(t time.Time) *time.Time { return &t }

	for _, c := range []struct {
		at   time.Time
		want []string
	}{
		{t0.Add(30 * time.Minute), []string{"pt", "s2"}},
		{t1.Add(time.Minute), []string{"pt", "re", "s2"}},
		{t2.Add(time.Minute), []string{"pt", "re"}},
	} {
		if got := list(domain.EventQuery{AsOf: at(c.at)}); !slices.Equal(got, c.want) {
			t.Errorf("at %v: %v, want %v", c.at, got, c.want)
		}
	}

	spatial := domain.EventQuery{
		AsOf: at(t1), BBox: &domain.BBox{MinLon: -10, MinLat: 36, MaxLon: -5, MaxLat: 43},
		Country: "PT", Geometry: true, SimplifyDegrees: 0.18,
	}
	if got := list(spatial); !slices.Equal(got, []string{"pt"}) {
		t.Errorf("bbox and country: %v", got)
	}
	recs, _, err := repo.List(ctx, domain.EventQuery{
		AsOf: at(t1), Near: &domain.Near{Lon: -8, Lat: 39, RadiusKm: 50}, Statuses: []domain.Status{domain.StatusActive},
		Types: domain.HazardTypes(), Limit: 50, Geometry: true,
	})
	if err != nil || len(recs) != 1 || recs[0].SourceEventID != "pt" || recs[0].DistanceKm == nil || len(recs[0].Geometry) == 0 {
		t.Fatalf("near: %v %v", ids(recs), err)
	}
}
