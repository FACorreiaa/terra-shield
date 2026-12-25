package store_test

import (
	"reflect"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

// Conflict deaths (ADR 46): the placed total covers every match, and the
// country-level one never holds a record that is also on the map.
func TestConflictDeaths(t *testing.T) {
	pool := testutil.DB(t)
	seedWorld(t, pool)
	repo := store.NewEventRepository(pool)
	ctx := t.Context()

	conflict := func(id string, lon, lat float64, deaths int) domain.Event {
		e := quake(id, lon, lat, 5, listNow)
		e.Type, e.Attrs = domain.TypeConflict, map[string]any{"deathsBest": deaths}
		return e
	}
	if _, err := repo.Upsert(ctx, "test", []domain.Event{
		conflict("pt-1", -8, 39, 10), conflict("pt-2", -8, 40, 5), conflict("es-1", 0, 40, 100),
		quake("not-a-conflict", -8, 41, 5, listNow),
	}); err != nil {
		t.Fatal(err)
	}

	// Before the first load of country-level rows there is no total: the
	// placed deaths alone would read as all of them.
	if got, ok, err := repo.ConflictDeaths(ctx, domain.EventQuery{Types: []domain.EventType{domain.TypeConflict}, Limit: 1}); err != nil || ok {
		t.Errorf("before a first load %+v, %v, %v", got, ok, err)
	}

	later := time.Now().Add(24 * time.Hour)
	country := []domain.CountryDeaths{
		{SourceEventID: "pt-sep", Lon: -8, Lat: 39.5, Deaths: 4000, Forces: "Russia", ForcesDeaths: 2000, ExpiresAt: later},
		{SourceEventID: "pt-oct", Lon: -8, Lat: 39.5, Deaths: 1000, Forces: "Russia", ForcesDeaths: 900, ExpiresAt: later},
		{SourceEventID: "es-oct", Lon: -3, Lat: 40, Deaths: 7, Forces: "France", ForcesDeaths: 3, ExpiresAt: later},
		{SourceEventID: "es-old", Lon: -3, Lat: 40, Deaths: 900, ExpiresAt: time.Now().Add(-time.Hour)},
		{SourceEventID: "es-zero", Lon: -3, Lat: 40, Deaths: 0, ExpiresAt: later},
		{SourceEventID: "pt-1", Lon: -8, Lat: 39.5, Deaths: 10, ExpiresAt: later}, // UCDP has since placed it
		{SourceEventID: "nowhere", Lon: -40, Lat: 0, Deaths: 3, ExpiresAt: later}, // no country there
	}
	n, err := repo.SaveCountryDeaths(ctx, country)
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 {
		t.Errorf("saved %d rows, want 6: one has no country", n)
	}

	base := domain.EventQuery{Types: []domain.EventType{domain.TypeConflict}, Statuses: []domain.Status{domain.StatusActive}, Limit: 1}
	// Named only when most of a country's deaths are one government's: 2,900
	// of Portugal's 5,000, but 3 of Spain's 7.
	pt, es := domain.CountryDeathTotal{ISO2: "PT", Deaths: 5000, Forces: "Russia", ForcesDeaths: 2900}, domain.CountryDeathTotal{ISO2: "ES", Deaths: 7}
	for name, c := range map[string]struct {
		bbox    *domain.BBox
		country string
		want    domain.ConflictDeaths
	}{
		"world, past the limit":   {want: domain.ConflictDeaths{Placed: 115, Unplaced: []domain.CountryDeathTotal{pt, es}}},
		"a city in Portugal":      {bbox: &domain.BBox{MinLon: -8.1, MinLat: 38.9, MaxLon: -7.9, MaxLat: 39.1}, want: domain.ConflictDeaths{Placed: 10, Unplaced: []domain.CountryDeathTotal{pt}}},
		"empty sea":               {bbox: &domain.BBox{MinLon: -40, MinLat: 0, MaxLon: -39, MaxLat: 1}, want: domain.ConflictDeaths{}},
		"across the antimeridian": {bbox: &domain.BBox{MinLon: 170, MinLat: 0, MaxLon: -9, MaxLat: 50}, want: domain.ConflictDeaths{Unplaced: []domain.CountryDeathTotal{pt}}},
		"one country":             {country: "ES", want: domain.ConflictDeaths{Placed: 100, Unplaced: []domain.CountryDeathTotal{es}}},
	} {
		q := base
		q.BBox, q.Country = c.bbox, c.country
		got, ok, err := repo.ConflictDeaths(ctx, q)
		if err != nil || !ok {
			t.Fatalf("%s: %v, %v", name, ok, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}

	// A later save corrects a row in place, and drops what has expired.
	if _, err := repo.SaveCountryDeaths(ctx, []domain.CountryDeaths{{SourceEventID: "es-oct", Lon: -3, Lat: 40, Deaths: 9, Forces: "France", ForcesDeaths: 9, ExpiresAt: later}}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := repo.ConflictDeaths(ctx, base)
	if err != nil || !ok || !reflect.DeepEqual(got.Unplaced, []domain.CountryDeathTotal{pt, {ISO2: "ES", Deaths: 9, Forces: "France", ForcesDeaths: 9}}) {
		t.Errorf("after a correction %+v, %v", got, err)
	}
	var old int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM conflict_country_deaths WHERE expires_at <= now()`).Scan(&old); err != nil || old != 0 {
		t.Errorf("%d expired rows kept, %v", old, err)
	}
}
