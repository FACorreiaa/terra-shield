package store_test

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

// The front line layer (ADR 43): place cells in, geodesic areas and
// simplified shapes out, and one stored window served by its hash.
func TestFrontLine(t *testing.T) {
	repo := store.NewFrontLineRepository(testutil.DB(t))
	ctx := context.Background()

	if _, ok, err := repo.State(ctx); ok || err != nil {
		t.Fatalf("state before a load: %v %v", ok, err)
	}
	// A 0.1° square at 48°N is about 11.1 km by 7.4 km.
	square := `{"type":"Polygon","coordinates":[[[38,48],[38.1,48],[38.1,48.1],[38,48.1],[38,48]]]}`
	// A bow tie is invalid; it is repaired, not refused.
	bowtie := `{"type":"MultiPolygon","coordinates":[[[[37,47],[37.1,47.1],[37.1,47],[37,47.1],[37,47]]]]}`
	places := []domain.FrontLinePlace{
		{ID: 1, Name: "Square", Geometry: json.RawMessage(square)},
		{ID: 2, Name: "Bow tie", Geometry: json.RawMessage(bowtie)},
	}
	if err := repo.ReplacePlaces(ctx, places); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReplacePlaces(ctx, places[:1]); err != nil { // replaced, not added
		t.Fatal(err)
	}
	if n, err := repo.PlaceCount(ctx); n != 1 || err != nil {
		t.Fatalf("count %d %v", n, err)
	}
	areas, err := repo.Areas(ctx, []int64{1, 99})
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := areas[1]; !ok || math.Abs(a-82.6) > 1 || len(areas) != 1 {
		t.Fatalf("areas %v, want about 82.6 km² for place 1 only", areas)
	}
	shapes, err := repo.Shapes(ctx, []int64{1}, 0.0005)
	if err != nil {
		t.Fatal(err)
	}
	var fc struct {
		Type     string `json:"type"`
		Features []struct {
			ID         int64                 `json:"id"`
			Properties map[string]string     `json:"properties"`
			Geometry   struct{ Type string } `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(shapes, &fc); err != nil || fc.Type != "FeatureCollection" || len(fc.Features) != 1 ||
		fc.Features[0].ID != 1 || fc.Features[0].Properties["name"] != "Square" || !strings.HasSuffix(fc.Features[0].Geometry.Type, "Polygon") {
		t.Fatalf("shapes %s %v", shapes, err)
	}
	if empty, err := repo.Shapes(ctx, nil, 0.0005); err != nil || !strings.Contains(string(empty), `"features" : []`) && !strings.Contains(string(empty), `"features":[]`) {
		t.Fatalf("no places: %s %v", empty, err)
	}

	newest := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	f := &domain.FrontLine{
		FrontLineState: domain.FrontLineState{ControlOID: "2026:abc", PlacesETag: `"e1"`, Newest: newest},
		Version:        "20261218053606977543",
		Days:           json.RawMessage(`[{"date":"2026-12-18","toRussia":[1],"toUkraine":[],"areaKm2":{"toRussia":82.6,"toUkraine":0}}]`),
		Holds:          json.RawMessage(`{"1":"R"}`),
		Shapes:         shapes, ShapesHash: "h1", UpdatedAt: newest.Add(6 * time.Hour),
	}
	for range 2 { // the second save replaces the first
		if err := repo.Save(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	st, ok, err := repo.State(ctx)
	if err != nil || !ok || st.ControlOID != "2026:abc" || st.PlacesETag != `"e1"` || !st.Newest.Equal(newest) {
		t.Fatalf("state %+v %v %v", st, ok, err)
	}
	got, ok, err := repo.Latest(ctx)
	if err != nil || !ok || got.Version != f.Version || got.ShapesHash != "h1" || !got.Newest.Equal(newest) || len(got.Shapes) != 0 {
		t.Fatalf("latest %+v %v %v", got, ok, err)
	}
	var days []map[string]any
	if err := json.Unmarshal(got.Days, &days); err != nil || len(days) != 1 {
		t.Fatalf("days %s %v", got.Days, err)
	}
	if b, ok, err := repo.ShapesByHash(ctx, "h1"); err != nil || !ok || string(b) != string(shapes) {
		t.Fatalf("shapes by hash: %v %v", ok, err)
	}
	if _, ok, err := repo.ShapesByHash(ctx, "old"); err != nil || ok {
		t.Fatalf("an old hash is not served: %v %v", ok, err)
	}
}
