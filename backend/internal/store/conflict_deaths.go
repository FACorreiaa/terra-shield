package store

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"shield/internal/domain"
	"shield/internal/store/eventsdb"
)

// SaveCountryDeaths stores the conflict records a source places only in a
// country (ADR 46) and drops the expired ones. It returns how many it
// stored: fewer than given when a reference point is in no country.
func (r *EventRepository) SaveCountryDeaths(ctx context.Context, rows []domain.CountryDeaths) (int, error) {
	p := eventsdb.UpsertCountryDeathsParams{
		Ids: make([]string, len(rows)), Lons: make([]float64, len(rows)), Lats: make([]float64, len(rows)),
		Deaths: make([]int32, len(rows)), Expires: make([]time.Time, len(rows)),
		Forces: make([]string, len(rows)), ForcesDeaths: make([]int32, len(rows)),
	}
	for i := range rows {
		d := &rows[i]
		p.Ids[i], p.Lons[i], p.Lats[i], p.Expires[i], p.Forces[i] = d.SourceEventID, d.Lon, d.Lat, d.ExpiresAt, d.Forces
		p.Deaths[i] = int32(min(d.Deaths, math.MaxInt32))             //nolint:gosec // bounded above, never negative
		p.ForcesDeaths[i] = int32(min(d.ForcesDeaths, math.MaxInt32)) //nolint:gosec // likewise
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	n, err := q.UpsertCountryDeaths(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("save country deaths: %w", err)
	}
	if err := q.DeleteExpiredCountryDeaths(ctx); err != nil {
		return 0, fmt.Errorf("expired country deaths: %w", err)
	}
	return int(n), tx.Commit(ctx)
}

// ConflictDeaths adds up the deaths of every conflict matching q, however
// many q.Limit would list, and of the records placed only in a country q's
// view touches. Of q's filters the second reads only BBox and Country: the
// rest describe events. ok is false until such records have been stored
// once: the first sum alone would read as everyone who died.
func (r *EventRepository) ConflictDeaths(ctx context.Context, q domain.EventQuery) (domain.ConflictDeaths, bool, error) {
	var out domain.ConflictDeaths
	var loaded bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM conflict_country_deaths)`).Scan(&loaded); err != nil {
		return out, false, fmt.Errorf("country deaths: %w", err)
	}
	if !loaded {
		return out, false, nil
	}

	var b sqlBuilder
	placed := `SELECT coalesce(sum((e.attrs ->> 'deathsBest')::bigint), 0)::bigint FROM events e` + listFilters(&b, &q)
	if err := r.pool.QueryRow(ctx, placed, b.args...).Scan(&out.Placed); err != nil {
		return out, false, fmt.Errorf("conflict deaths: %w", err)
	}

	// A record UCDP has since placed is on the map and in the first total.
	var c sqlBuilder
	unplaced := `
SELECT d.iso2, coalesce(d.forces, ''), sum(d.deaths)::bigint, coalesce(sum(d.forces_deaths), 0)::bigint
FROM conflict_country_deaths d
JOIN countries c ON c.iso2 = d.iso2
WHERE d.deaths > 0 AND d.expires_at > now()
  AND NOT EXISTS (SELECT 1 FROM events e WHERE e.type = 'conflict' AND e.status = 'active' AND e.source_event_id = d.source_event_id)`
	if q.BBox != nil {
		unplaced += "\n  AND " + inBox(&c, "c.geom", q.BBox)
	}
	if q.Country != "" {
		unplaced += "\n  AND d.iso2 = " + c.arg(q.Country)
	}
	rows, err := r.pool.Query(ctx, unplaced+"\nGROUP BY 1, 2 ORDER BY 1, 2", c.args...)
	if err != nil {
		return out, false, fmt.Errorf("country deaths: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var part domain.CountryDeathTotal // one country's, of one government's forces
		if err := rows.Scan(&part.ISO2, &part.Forces, &part.Deaths, &part.ForcesDeaths); err != nil {
			return out, false, fmt.Errorf("country deaths: %w", err)
		}
		n := len(out.Unplaced)
		if n == 0 || out.Unplaced[n-1].ISO2 != part.ISO2 {
			out.Unplaced = append(out.Unplaced, part)
			continue
		}
		t := &out.Unplaced[n-1]
		t.Deaths += part.Deaths
		if part.ForcesDeaths > t.ForcesDeaths {
			t.Forces, t.ForcesDeaths = part.Forces, part.ForcesDeaths
		}
	}
	if err := rows.Err(); err != nil {
		return out, false, fmt.Errorf("country deaths: %w", err)
	}
	for i := range out.Unplaced {
		if t := &out.Unplaced[i]; t.ForcesDeaths*2 <= t.Deaths {
			t.Forces, t.ForcesDeaths = "", 0
		}
	}
	slices.SortStableFunc(out.Unplaced, func(a, b domain.CountryDeathTotal) int { return cmp.Compare(b.Deaths, a.Deaths) })
	return out, true, nil
}
