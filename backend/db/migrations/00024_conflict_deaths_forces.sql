-- +goose Up
-- Whose forces a country-level row counts, when UCDP says so and they are
-- not the country's own (ADR 46): the monthly records of Russian losses in
-- Ukraine. Nullable, so the version before this one can still write rows.
ALTER TABLE conflict_country_deaths
    ADD COLUMN forces        text,
    ADD COLUMN forces_deaths integer CHECK (forces_deaths >= 0);

-- +goose Down
ALTER TABLE conflict_country_deaths
    DROP COLUMN forces_deaths,
    DROP COLUMN forces;
