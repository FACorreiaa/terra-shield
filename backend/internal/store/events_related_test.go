package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

// Related links (ADR 41): events for the same volcano from other sources,
// joined by GVP number, official warnings first, then by source; other
// volcanoes, other types and conflicts never link.
func TestEventRelated(t *testing.T) {
	pool := testutil.DB(t)
	seedWorld(t, pool)
	ctx := context.Background()
	repo := store.NewEventRepository(pool)
	sources := store.NewSourceRepository(pool)
	for _, id := range []string{"eonet", "usgs-volcano", "vaac"} {
		if err := sources.Register(ctx, domain.SourceInfo{
			ID: id, Name: id, URL: "https://example.org", License: "PD", Attribution: id, PollInterval: time.Minute, Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	geom, _ := json.Marshal(map[string]any{"type": "Point", "coordinates": []float64{-155.29, 19.42}})
	ev := func(id string, typ domain.EventType, kind domain.Kind, vnum string) domain.Event {
		attrs := map[string]any{}
		if vnum != "" {
			attrs["vnum"] = vnum
		}
		return domain.Event{
			SourceEventID: id, Type: typ, Kind: kind, Status: domain.StatusActive, Severity: "moderate",
			Title: id, Geometry: geom, ObservedAt: at, UpdatedAt: at, Attrs: attrs,
		}
	}
	upsert := func(source string, es ...domain.Event) {
		t.Helper()
		if _, err := repo.Upsert(ctx, source, es); err != nil {
			t.Fatal(err)
		}
	}
	// kilauea-eonet-2 is a second EONET episode of the same volcano: the
	// same source, so not "also reported by".
	upsert("eonet", ev("kilauea-eonet", domain.TypeVolcano, domain.KindObserved, "332010"),
		ev("kilauea-eonet-2", domain.TypeVolcano, domain.KindObserved, "332010"),
		ev("other-eonet", domain.TypeVolcano, domain.KindObserved, "111111"),
		ev("nameless-eonet", domain.TypeVolcano, domain.KindObserved, ""))
	upsert("vaac", ev("kilauea-ash", domain.TypeVolcanicAsh, domain.KindObserved, "332010"))
	upsert("usgs-volcano", ev("kilauea-usgs", domain.TypeVolcano, domain.KindWarning, "332010"))
	// A conflict carrying the same attr never links.
	upsert("test", ev("clash", domain.TypeConflict, domain.KindObserved, "332010"))

	idOf := func(sourceEventID string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM events WHERE source_event_id = $1`, sourceEventID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	related := func(sourceEventID string) []string {
		t.Helper()
		d, err := repo.Detail(ctx, idOf(sourceEventID))
		if err != nil {
			t.Fatal(err)
		}
		if d.Related == nil {
			t.Fatalf("%s: related is nil, want a list", sourceEventID)
		}
		out := make([]string, 0, len(d.Related))
		for _, r := range d.Related {
			if _, err := uuid.Parse(r.ID); err != nil || r.Title == "" {
				t.Errorf("%s: related %+v", sourceEventID, r)
			}
			out = append(out, r.SourceID+"/"+string(r.Kind))
		}
		return out
	}

	for id, want := range map[string][]string{
		"kilauea-eonet":  {"usgs-volcano/warning", "vaac/observed"},
		"kilauea-ash":    {"usgs-volcano/warning", "eonet/observed", "eonet/observed"},
		"kilauea-usgs":   {"eonet/observed", "eonet/observed", "vaac/observed"},
		"other-eonet":    {},
		"nameless-eonet": {},
		"clash":          {},
	} {
		if got := related(id); !slices.Equal(got, want) {
			t.Errorf("%s related %v, want %v", id, got, want)
		}
	}

	// At most maxRelated (10), active before ended within a source.
	var many []domain.Event
	for i := range 12 {
		e := ev(fmt.Sprintf("ash-%02d", i), domain.TypeVolcanicAsh, domain.KindObserved, "222222")
		if i == 0 {
			e.Status, e.EndedAt = domain.StatusResolved, &at
		}
		many = append(many, e)
	}
	upsert("vaac", many...)
	upsert("usgs-volcano", ev("capped-usgs", domain.TypeVolcano, domain.KindWarning, "222222"))
	d, err := repo.Detail(ctx, idOf("capped-usgs"))
	if err != nil || len(d.Related) != 10 || d.Related[9].Status != domain.StatusActive {
		t.Fatalf("capped: %d related, %v", len(d.Related), err)
	}
}
