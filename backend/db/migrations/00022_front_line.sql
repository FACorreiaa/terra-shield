-- +goose Up
-- Front line changes in Ukraine (ADR 43): VIINA's tessellation of Ukraine
-- into one cell per populated place, and the computed window. Not events:
-- the layer is replaced whole on each new VIINA release.
CREATE TABLE front_line_places (
    geonameid bigint PRIMARY KEY,
    name      text                          NOT NULL,
    geom      geometry(MultiPolygon, 4326)  NOT NULL
);

-- One row: the newest computed window. days and holds are the JSON the
-- API serves; shapes is the GeoJSON of every place they name, served
-- under its SHA-256 so clients can cache it forever.
CREATE TABLE front_line (
    id           smallint    PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    control_oid  text        NOT NULL, -- Git LFS oid of the control file(s) read
    places_etag  text        NOT NULL, -- ETag of the tessellation read
    version      text        NOT NULL, -- VIINA's vcontrol_version
    newest_date  date        NOT NULL,
    days         jsonb       NOT NULL,
    holds        jsonb       NOT NULL,
    shapes       bytea       NOT NULL,
    shapes_hash  text        NOT NULL,
    updated_at   timestamptz NOT NULL
);

-- +goose Down
DROP TABLE front_line;
DROP TABLE front_line_places;
