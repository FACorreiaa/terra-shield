package jma

import (
	"context"
	"testing"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

// Against PostGIS: Talim's overlapping hulls are stored as one valid area
// (the structure repair unions them) that covers every forecast center;
// the same report again writes nothing, so the stream cursor stays put.
func TestConeStoredAsOneArea(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	if err := store.NewSourceRepository(pool).Register(ctx, New(nil, nil, nil).Info()); err != nil {
		t.Fatal(err)
	}
	r := mustReport(t, talim)
	e, err := build(r)
	if err != nil {
		t.Fatal(err)
	}
	events := store.NewEventRepository(pool)
	if n, err := events.Upsert(ctx, ID, []domain.Event{e}); err != nil || n != 1 {
		t.Fatalf("stored %d, %v", n, err)
	}
	var valid bool
	var parts int
	var kind string
	var lon, lat float64
	if err := pool.QueryRow(ctx, `SELECT ST_IsValid(geom::geometry), ST_NumGeometries(geom::geometry), kind,
			ST_X(centroid::geometry), ST_Y(centroid::geometry)
		FROM events WHERE source_id = $1 AND source_event_id = 'TC1725'`, ID).Scan(&valid, &parts, &kind, &lon, &lat); err != nil {
		t.Fatal(err)
	}
	if !valid || parts != 1 || kind != "forecast" || lon != 125.5 || lat != 25.5 {
		t.Fatalf("valid %v, %d parts, kind %s, pin %v,%v", valid, parts, kind, lon, lat)
	}
	for _, f := range r.Fixes[2:] {
		var in bool
		if err := pool.QueryRow(ctx, `SELECT ST_Intersects(geom, ST_MakePoint($2, $3)::geography)
			FROM events WHERE source_id = $1`, ID, f.Lon, f.Lat).Scan(&in); err != nil {
			t.Fatal(err)
		}
		if !in {
			t.Fatalf("%d h center outside the stored cone", f.Tau)
		}
	}
	again, err := build(mustReport(t, talim))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := events.Upsert(ctx, ID, []domain.Event{again}); err != nil || n != 0 {
		t.Fatalf("an unchanged report wrote %d, %v", n, err)
	}
}
