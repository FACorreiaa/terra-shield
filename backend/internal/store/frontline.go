package store

import (
	"context"
	"errors"
	"fmt"

	"shield/internal/domain"
	"shield/internal/store/frontlinedb"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FrontLineRepository stores the front line layer (ADR 43): VIINA's place
// cells and the newest computed window.
type FrontLineRepository struct {
	pool *pgxpool.Pool
	q    *frontlinedb.Queries
}

// NewFrontLineRepository builds a FrontLineRepository on pool.
func NewFrontLineRepository(pool *pgxpool.Pool) *FrontLineRepository {
	return &FrontLineRepository{pool: pool, q: frontlinedb.New(pool)}
}

// State reports the last load; ok is false before the first.
func (r *FrontLineRepository) State(ctx context.Context) (domain.FrontLineState, bool, error) {
	row, err := r.q.GetFrontLineState(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.FrontLineState{}, false, nil
	}
	if err != nil {
		return domain.FrontLineState{}, false, err
	}
	return domain.FrontLineState{ControlOID: row.ControlOid, PlacesETag: row.PlacesEtag, Newest: row.NewestDate.Time}, true, nil
}

// PlaceCount is how many place cells are stored.
func (r *FrontLineRepository) PlaceCount(ctx context.Context) (int64, error) {
	return r.q.CountFrontLinePlaces(ctx)
}

// placeBatch keeps one INSERT's parameters to a few megabytes.
const placeBatch = 2000

// ReplacePlaces swaps every place cell in one transaction. A geometry
// PostGIS finds invalid is repaired, keeping its polygons.
func (r *FrontLineRepository) ReplacePlaces(ctx context.Context, places []domain.FrontLinePlace) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM front_line_places`); err != nil {
		return err
	}
	for i := 0; i < len(places); i += placeBatch {
		batch := places[i:min(i+placeBatch, len(places))]
		ids := make([]int64, len(batch))
		names := make([]string, len(batch))
		geoms := make([]string, len(batch))
		for j := range batch {
			ids[j], names[j], geoms[j] = batch[j].ID, batch[j].Name, string(batch[j].Geometry)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO front_line_places (geonameid, name, geom)
			SELECT id, name, ST_Multi(ST_CollectionExtract(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON(g), 4326)), 3))
			FROM unnest($1::bigint[], $2::text[], $3::text[]) AS p(id, name, g)`, ids, names, geoms); err != nil {
			return fmt.Errorf("insert front line places: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// Areas is each place's geodesic area in square kilometres. A place with
// no stored cell is left out.
func (r *FrontLineRepository) Areas(ctx context.Context, ids []int64) (map[int64]float64, error) {
	rows, err := r.q.FrontLineAreas(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]float64, len(rows))
	for _, row := range rows {
		out[row.Geonameid] = row.Km2
	}
	return out, nil
}

// Shapes is the cells of ids as a GeoJSON FeatureCollection, simplified
// to tolerance degrees.
func (r *FrontLineRepository) Shapes(ctx context.Context, ids []int64, tolerance float64) ([]byte, error) {
	s, err := r.q.FrontLineShapes(ctx, frontlinedb.FrontLineShapesParams{Ids: ids, Tolerance: tolerance})
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// Save replaces the computed window.
func (r *FrontLineRepository) Save(ctx context.Context, f *domain.FrontLine) error {
	return r.q.UpsertFrontLine(ctx, frontlinedb.UpsertFrontLineParams{
		ControlOid: f.ControlOID, PlacesEtag: f.PlacesETag, Version: f.Version,
		NewestDate: pgtype.Date{Time: f.Newest, Valid: true},
		Days:       f.Days, Holds: f.Holds, Shapes: f.Shapes, ShapesHash: f.ShapesHash, UpdatedAt: f.UpdatedAt,
	})
}

// Latest is the window without its shapes; ok is false before a first load.
func (r *FrontLineRepository) Latest(ctx context.Context) (*domain.FrontLine, bool, error) {
	row, err := r.q.GetFrontLine(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &domain.FrontLine{
		FrontLineState: domain.FrontLineState{Newest: row.NewestDate.Time},
		Version:        row.Version, Days: row.Days, Holds: row.Holds,
		ShapesHash: row.ShapesHash, UpdatedAt: row.UpdatedAt.UTC(),
	}, true, nil
}

// ShapesByHash is the stored GeoJSON when hash is the current one.
func (r *FrontLineRepository) ShapesByHash(ctx context.Context, hash string) ([]byte, bool, error) {
	b, err := r.q.GetFrontLineShapes(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}
