-- +goose Up
-- Conflict deaths UCDP places only in a country (ADR 46), such as a month
-- of a war's losses in one record. Never events: they have no spot to draw.
-- The conflicts layer adds them up beside the events in view.
CREATE TABLE conflict_country_deaths (
    source_event_id text        PRIMARY KEY,
    iso2            char(2)     NOT NULL REFERENCES countries (iso2),
    deaths          integer     NOT NULL CHECK (deaths >= 0),
    expires_at      timestamptz NOT NULL -- 90 days after its end date, as events
);

-- +goose Down
DROP TABLE conflict_country_deaths;
