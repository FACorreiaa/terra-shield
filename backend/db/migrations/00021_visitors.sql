-- Visitor count for facorreia.com/apps (ADR 42). Shield has no accounts,
-- so it counts the different browsers that use the web app each UTC day,
-- without storing an address. A browser's mark is an HMAC of its network
-- address and user agent under that day's random salt. Salts and marks
-- are deleted once their day is over; only the daily total stays.

-- +goose Up
CREATE TABLE visitor_days (
    day      date    PRIMARY KEY,
    visitors integer NOT NULL DEFAULT 0
);

-- The salt is kept for its day only, so a restart or a second API pod
-- marks a browser the same way all day.
CREATE TABLE visitor_salts (
    day  date  PRIMARY KEY,
    salt bytea NOT NULL
);

CREATE TABLE visitor_marks (
    day  date  NOT NULL,
    mark bytea NOT NULL,
    PRIMARY KEY (day, mark)
);

-- +goose Down
DROP TABLE visitor_marks;
DROP TABLE visitor_salts;
DROP TABLE visitor_days;
