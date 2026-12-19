-- name: GetFrontLineState :one
SELECT control_oid, places_etag, newest_date
FROM front_line
WHERE id = 1;

-- name: CountFrontLinePlaces :one
SELECT count(*) FROM front_line_places;

-- name: GetFrontLine :one
SELECT version, newest_date, days, holds, shapes_hash, updated_at
FROM front_line
WHERE id = 1;

-- name: GetFrontLineShapes :one
SELECT shapes
FROM front_line
WHERE id = 1 AND shapes_hash = @shapes_hash;

-- name: FrontLineAreas :many
-- Geodesic area of each place's cell, in square kilometres.
SELECT geonameid, (ST_Area(geom::geography) / 1e6)::float8 AS km2
FROM front_line_places
WHERE geonameid = ANY(@ids::bigint[]);

-- name: FrontLineShapes :one
-- The cells as one GeoJSON FeatureCollection, simplified for the map.
SELECT json_build_object(
    'type', 'FeatureCollection',
    'features', COALESCE(json_agg(json_build_object(
        'type', 'Feature',
        'id', geonameid,
        'properties', json_build_object('name', name),
        'geometry', ST_AsGeoJSON(ST_SimplifyPreserveTopology(geom, @tolerance::float8), 5)::json
    ) ORDER BY geonameid), '[]'::json)
)::text AS geojson
FROM front_line_places
WHERE geonameid = ANY(@ids::bigint[]);

-- name: UpsertFrontLine :exec
INSERT INTO front_line (id, control_oid, places_etag, version, newest_date, days, holds, shapes, shapes_hash, updated_at)
VALUES (1, @control_oid, @places_etag, @version, @newest_date, @days, @holds, @shapes, @shapes_hash, @updated_at)
ON CONFLICT (id) DO UPDATE SET
    control_oid = EXCLUDED.control_oid,
    places_etag = EXCLUDED.places_etag,
    version     = EXCLUDED.version,
    newest_date = EXCLUDED.newest_date,
    days        = EXCLUDED.days,
    holds       = EXCLUDED.holds,
    shapes      = EXCLUDED.shapes,
    shapes_hash = EXCLUDED.shapes_hash,
    updated_at  = EXCLUDED.updated_at;
