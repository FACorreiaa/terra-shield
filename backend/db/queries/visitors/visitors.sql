-- name: InsertSalt :exec
-- The day's salt; the first one written wins.
INSERT INTO visitor_salts (day, salt) VALUES ($1, $2) ON CONFLICT (day) DO NOTHING;

-- name: GetSalt :one
SELECT salt FROM visitor_salts WHERE day = $1;

-- name: MarkVisitor :one
-- Records a browser's mark for the day and, the first time only, adds one
-- to the day's total. Returns 1 when the mark is new, 0 when it was seen.
WITH new AS (
    INSERT INTO visitor_marks (day, mark) VALUES (sqlc.arg(day), sqlc.arg(mark))
    ON CONFLICT DO NOTHING
    RETURNING day
), counted AS (
    INSERT INTO visitor_days (day, visitors)
    SELECT day, 1 FROM new
    ON CONFLICT (day) DO UPDATE SET visitors = visitor_days.visitors + 1
    RETURNING day
)
SELECT count(*)::integer FROM counted;

-- name: Visits :one
-- Visitors summed over the days from since: a browser counts once a day.
SELECT COALESCE(sum(visitors), 0)::bigint FROM visitor_days WHERE day >= sqlc.arg(since);

-- name: PurgeSalts :execrows
DELETE FROM visitor_salts WHERE day < $1;

-- name: PurgeMarks :execrows
DELETE FROM visitor_marks WHERE day < $1;
