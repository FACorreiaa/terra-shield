package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"shield/internal/domain"
	"shield/internal/store/eventsdb"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// List reads events matching q, most severe first, then most recently
// updated. It returns at most q.Limit records and reports whether more
// matched. Filters are bound parameters; only fixed SQL fragments are
// concatenated.
func (r *EventRepository) List(ctx context.Context, q domain.EventQuery) ([]domain.EventRecord, bool, error) {
	if q.AsOf == nil {
		return listEvents(ctx, r.pool, q)
	}
	// Replay runs per-row subqueries whose estimated cost crosses
	// jit_above_cost once a few thousand rows were seen by `at`; compiling
	// them cost 340 ms against a 43 ms query (ADR 39), so JIT is off for it.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, false, fmt.Errorf("replay: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
		return nil, false, fmt.Errorf("replay: %w", err)
	}
	return listEvents(ctx, tx, q)
}

// FirstSeen is when Shield first saw any event it still holds (the zero
// time when none): where replay's record begins. It reads one end of
// events_first_seen_idx. Nothing resolved is purged for 90 days, so it
// holds while the record is shorter than replay's window.
func (r *EventRepository) FirstSeen(ctx context.Context) (time.Time, error) {
	var first *time.Time
	if err := r.pool.QueryRow(ctx, `SELECT min(first_seen_at) FROM events WHERE first_seen_at IS NOT NULL`).Scan(&first); err != nil {
		return time.Time{}, fmt.Errorf("first seen: %w", err)
	}
	if first == nil {
		return time.Time{}, nil
	}
	return *first, nil
}

// querier is a pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// mapGeometry is an event's shape for a map at a given tolerance ($tol,
// degrees): simplified, and without the parts too small to see. Coastal
// warnings are made of zones that carry every islet (two thirds of the
// 16,780 parts in the NWS forecast zones are under 1 km²), and
// simplification keeps every part: one Chesapeake Bay warning was 1,084
// parts. A part smaller than a pixel (the tolerance is half of one) is
// dropped; if every part is, the largest stays, so no event loses its
// shape. Only shapes with an area are filtered (multipolygons, and
// collections that hold one, whose stray lines and points go with the
// small parts): points, lines and single polygons pass as they are.
//
// ST_Simplify keeps collapsed rings (preserveCollapsed), so a small storm
// stays visible at zoom 2. It is plain ST_Simplify, not the
// topology-preserving variant: that one refuses to simplify rings that
// would touch a neighbour, so on coastal zones it kept four times the
// points and took 969 ms for what this does in 8 (all active events,
// 2026-11-26). A map shape may self-intersect where parts were close; it
// is drawn, never measured. Detail (GET /v1/events/{id}) and country
// assignment use the stored shape.
const mapGeometry = `ST_Simplify(
  CASE WHEN GeometryType(e.geom::geometry) IN ('MULTIPOLYGON', 'GEOMETRYCOLLECTION') AND ST_NumGeometries(e.geom::geometry) > 1
        AND ST_Area(e.geom::geometry) > 0 THEN COALESCE(
    (SELECT ST_Collect(d.geom) FROM ST_Dump(e.geom::geometry) d WHERE ST_Area(d.geom) >= 4 * $tol * $tol),
    (SELECT d.geom FROM ST_Dump(e.geom::geometry) d ORDER BY ST_Area(d.geom) DESC LIMIT 1))
  ELSE e.geom::geometry END, $tol, true)`

// mapDecimals is the coordinate precision a tolerance can show: one digit
// finer than the tolerance, from 1 to 5 decimals. At zoom 2 (0.18°) two
// decimals (1 km) are already finer than a pixel; digits are what gzip
// cannot compress.
func mapDecimals(tolerance float64) int {
	return min(5, max(1, int(math.Ceil(-math.Log10(tolerance)))+1))
}

func listEvents(ctx context.Context, db querier, q domain.EventQuery) ([]domain.EventRecord, bool, error) {
	if q.Limit <= 0 {
		return nil, false, fmt.Errorf("event query: limit must be positive")
	}
	var b sqlBuilder
	geometry := "NULL::text"
	if q.Geometry {
		g, digits := "e.geom::geometry", "5" // 5 decimals ≈ 1 m
		if q.SimplifyDegrees > 0 {
			tol := b.arg(q.SimplifyDegrees)
			g = strings.ReplaceAll(mapGeometry, "$tol", tol+"::float8")
			digits = b.arg(mapDecimals(q.SimplifyDegrees)) + "::int"
		}
		geometry = "ST_AsGeoJSON(" + g + ", " + digits + ")"
	}
	distance, order := "NULL::float8", ""
	if q.Near != nil {
		d := "ST_Distance(e.geom, " + nearPoint(&b, q.Near) + ")"
		distance = "round((" + d + " / 1000)::numeric, 1)::float8"
		order = d + ", "
	}
	from := "events e"
	if q.AsOf != nil {
		statuses := ""
		if len(q.Statuses) > 0 {
			statuses = b.arg(strs(q.Statuses))
		}
		from = "(" + replaySource(b.arg(*q.AsOf)+"::timestamptz", statuses) + ") e"
	}
	where := listFilters(&b, &q)
	sql := `
SELECT ` + recordColumns + `,
       ` + geometry + `,
       ` + distance + `
FROM ` + from + where + `
ORDER BY ` + order + `array_position(ARRAY['minor','moderate','severe','extreme'], e.severity) DESC, e.updated_at DESC, e.id
LIMIT ` + b.arg(q.Limit+1)

	rows, err := db.Query(ctx, sql, b.args...)
	if err != nil {
		return nil, false, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var out []domain.EventRecord
	for rows.Next() {
		var dist *float64
		rec, err := scanRecord(rows, &dist)
		if err != nil {
			return nil, false, err
		}
		rec.DistanceKm = dist
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("list events: %w", err)
	}
	if len(out) > q.Limit {
		return out[:q.Limit], true, nil
	}
	return out, false, nil
}

// recordColumns are what scanRecord reads, in order, from events e.
const recordColumns = `e.id::text, e.source_id, e.source_event_id, e.type, e.kind, e.status, e.severity,
       e.source_severity, e.title, e.summary,
       ST_Y(e.centroid::geometry), ST_X(e.centroid::geometry),
       e.started_at, e.observed_at, e.updated_at, e.ended_at, e.fetched_at, e.url, e.attrs,
       COALESCE((SELECT json_agg(json_build_object('iso2', ec.iso2, 'relation', ec.relation, 'distanceKm', ec.distance_km)
                                 ORDER BY ec.relation = 'nearby', ec.distance_km, ec.iso2)
                 FROM event_countries ec WHERE ec.event_id = e.id), '[]'::json)`

// maxRevisions bounds the history returned with an event.
const maxRevisions = 50

// Detail reads one event by id with its exact geometry, its source and its
// newest revisions. A missing id is domain.ErrNotFound.
func (r *EventRepository) Detail(ctx context.Context, id uuid.UUID) (domain.EventDetail, error) {
	var (
		d           domain.EventDetail
		pollSeconds int32
		lastError   *string
	)
	src := &d.Source
	row := r.pool.QueryRow(ctx, `
SELECT `+recordColumns+`,
       ST_AsGeoJSON(e.geom::geometry, 6),
       s.id, s.name, s.url, s.license, s.attribution, s.poll_interval_seconds, s.enabled,
       s.last_success_at, s.last_error, s.last_error_at
FROM events e
JOIN sources s ON s.id = e.source_id
WHERE e.id = $1`, id)
	rec, err := scanRecord(row,
		&src.ID, &src.Name, &src.URL, &src.License, &src.Attribution, &pollSeconds, &src.Enabled,
		&src.LastSuccessAt, &lastError, &src.LastErrorAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.EventRecord = rec
	src.PollInterval = time.Duration(pollSeconds) * time.Second
	src.LastError = deref(lastError)

	revs, err := eventsdb.New(r.pool).ListEventRevisions(ctx, eventsdb.ListEventRevisionsParams{EventID: id, MaxRows: maxRevisions})
	if err != nil {
		return d, fmt.Errorf("event %s revisions: %w", id, err)
	}
	d.Revisions = make([]domain.Revision, 0, len(revs))
	for _, rv := range revs {
		var changes map[string]any
		if err := json.Unmarshal(rv.Changes, &changes); err != nil {
			return d, fmt.Errorf("event %s revision: %w", id, err)
		}
		d.Revisions = append(d.Revisions, domain.Revision{At: rv.At, Changes: changes})
	}
	if d.Related, err = r.related(ctx, &d.EventRecord); err != nil {
		return d, fmt.Errorf("event %s related: %w", id, err)
	}
	return d, nil
}

// maxRelated bounds the related events returned with an event.
const maxRelated = 10

// related lists the other sources' events for the same volcano (ADR 41), joined by
// its GVP number (attrs.vnum: EONET's volcanoes, USGS's alert levels and
// the VAAC's ash): official warnings first, then by source, so the list
// keeps its order between reads. It is read, never stored, so a purged or
// superseded event leaves no dangling id. Other types link to nothing.
func (r *EventRepository) related(ctx context.Context, rec *domain.EventRecord) ([]domain.RelatedEvent, error) {
	out := []domain.RelatedEvent{}
	vnum, _ := rec.Attrs["vnum"].(string)
	if vnum == "" || (rec.Type != domain.TypeVolcano && rec.Type != domain.TypeVolcanicAsh) {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
SELECT e.id::text, e.source_id, e.type, e.kind, e.status, e.title
FROM events e
WHERE e.type IN ('volcano', 'volcanic_ash') AND e.attrs ->> 'vnum' = $1 AND e.source_id <> $2
ORDER BY e.kind = 'warning' DESC, e.source_id, e.status = 'active' DESC, e.updated_at DESC, e.id
LIMIT $3`, vnum, rec.SourceID, maxRelated)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			rel               domain.RelatedEvent
			typ, kind, status string
		)
		if err := rows.Scan(&rel.ID, &rel.SourceID, &typ, &kind, &status, &rel.Title); err != nil {
			return nil, err
		}
		rel.Type, rel.Kind, rel.Status = domain.EventType(typ), domain.Kind(kind), domain.Status(status)
		out = append(out, rel)
	}
	return out, rows.Err()
}

// inBox is the test that a geography column touches bb.
func inBox(b *sqlBuilder, column string, bb *domain.BBox) string {
	env := func(minLon, maxLon float64) string {
		return "ST_Intersects(" + column + "::geometry, ST_MakeEnvelope(" +
			b.arg(minLon) + ", " + b.arg(bb.MinLat) + ", " + b.arg(maxLon) + ", " + b.arg(bb.MaxLat) + ", 4326))"
	}
	if bb.MinLon <= bb.MaxLon {
		return env(bb.MinLon, bb.MaxLon)
	}
	// Crosses the antimeridian: two rectangles.
	return "(" + env(bb.MinLon, 180) + " OR " + env(-180, bb.MaxLon) + ")"
}

func listFilters(b *sqlBuilder, q *domain.EventQuery) string {
	var where []string
	if q.BBox != nil {
		where = append(where, inBox(b, "e.geom", q.BBox))
	}
	if len(q.Types) > 0 {
		where = append(where, "e.type = ANY("+b.arg(strs(q.Types))+")")
	}
	if len(q.Severities) > 0 {
		where = append(where, "e.severity = ANY("+b.arg(q.Severities)+")")
	}
	if len(q.Kinds) > 0 {
		where = append(where, "e.kind = ANY("+b.arg(strs(q.Kinds))+")")
	}
	if len(q.Sources) > 0 {
		where = append(where, "e.source_id = ANY("+b.arg(q.Sources)+")")
	}
	if len(q.Statuses) > 0 {
		where = append(where, "e.status = ANY("+b.arg(strs(q.Statuses))+")")
	}
	if q.Country != "" {
		where = append(where, "EXISTS (SELECT 1 FROM event_countries ec WHERE ec.event_id = e.id AND ec.iso2 = "+b.arg(q.Country)+")")
	}
	if q.Near != nil {
		// On geography, so the radius is in metres on the ellipsoid and the
		// GiST index on geom serves it.
		where = append(where, "ST_DWithin(e.geom, "+nearPoint(b, q.Near)+", "+b.arg(q.Near.RadiusKm*1000)+")")
	}
	// The window holds what was going on during it (owner, 2026-11-26;
	// ADR 36): an event matches when its span overlaps the window. An
	// active event is still going on, so it matches any since: a 2002
	// eruption or a two-week fire belongs on a map of "now". A resolved one
	// matches since by the time it ended, so a GDACS fire re-sent today that
	// ended four days ago is not "resolved in the last 24 h". Until matches
	// either by its start (its observation when it has none), so a warning
	// issued for tomorrow is not yet going on.
	if q.Since != nil {
		where = append(where, "(e.status = 'active' OR coalesce(e.ended_at, e.updated_at) >= "+b.arg(*q.Since)+")")
	}
	if q.Until != nil {
		where = append(where, "coalesce(e.started_at, e.observed_at) < "+b.arg(*q.Until))
	}
	if len(where) == 0 {
		return ""
	}
	return "\nWHERE " + strings.Join(where, "\n  AND ")
}

// nearPoint is the query point of a near filter, as geography.
func nearPoint(b *sqlBuilder, n *domain.Near) string {
	return "ST_SetSRID(ST_MakePoint(" + b.arg(n.Lon) + ", " + b.arg(n.Lat) + "), 4326)::geography"
}

type rowScanner interface {
	Scan(dest ...any) error
}

// scanRecord reads recordColumns plus the geometry column, then any extra
// columns the caller selected after them.
func scanRecord(row rowScanner, extra ...any) (domain.EventRecord, error) {
	var (
		rec                          domain.EventRecord
		typ, kind, status            string
		sourceSeverity, summary, url *string
		attrs, countries             []byte
		geometry                     *string
		startedAt, endedAt           *time.Time
	)
	dest := append([]any{
		&rec.ID, &rec.SourceID, &rec.SourceEventID, &typ, &kind, &status, &rec.Severity,
		&sourceSeverity, &rec.Title, &summary, &rec.Latitude, &rec.Longitude,
		&startedAt, &rec.ObservedAt, &rec.UpdatedAt, &endedAt, &rec.FetchedAt, &url, &attrs,
		&countries, &geometry,
	}, extra...)
	if err := row.Scan(dest...); err != nil {
		return rec, fmt.Errorf("scan event: %w", err)
	}
	rec.Type, rec.Kind, rec.Status = domain.EventType(typ), domain.Kind(kind), domain.Status(status)
	rec.SourceSeverity, rec.Summary, rec.URL = deref(sourceSeverity), deref(summary), deref(url)
	rec.StartedAt, rec.EndedAt = startedAt, endedAt
	if err := json.Unmarshal(attrs, &rec.Attrs); err != nil {
		return rec, fmt.Errorf("event %s attrs: %w", rec.ID, err)
	}
	if err := json.Unmarshal(countries, &rec.Countries); err != nil {
		return rec, fmt.Errorf("event %s countries: %w", rec.ID, err)
	}
	if geometry != nil {
		rec.Geometry = json.RawMessage(*geometry)
	}
	return rec, nil
}

// sqlBuilder numbers bind parameters as fragments are added.
type sqlBuilder struct {
	args []any
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// replaySource is the events table as Shield showed it at $at (ADR 39):
// the rows seen active by then, with the same column names, and each
// field a revision records (status, severity, source severity, title,
// end) as it was then. A row is seen from its first sighting, or, with
// none (it arrived ended, or was stored before migration 00017), from
// its first revision back to active. updated_at is the last revision by
// $at, else that sighting. Geometry and the rest are as stored now, and
// so is a title changed alone (a rename alone is not a revision, ADR 6).
//
// statuses, when not empty, is the placeholder of the statuses the list
// asks for: a row whose stored status is not one of them and whose
// status no revision after $at records cannot match, so it is left out
// before the per-row subqueries run.
func replaySource(at, statuses string) string {
	// then is column as it was at $at: the "from" of the first revision
	// after $at that records key, or the stored value when none did. A
	// revision's presence decides, not COALESCE: "from" can be null (no
	// end yet, no source severity).
	after := func(key string) string {
		return `FROM event_revisions r WHERE r.event_id = ev.id AND r.at > ` + at + ` AND r.changes ? '` + key + `'`
	}
	then := func(key, column, cast string) string {
		return `CASE WHEN EXISTS (SELECT 1 ` + after(key) + `)
            THEN (SELECT (r.changes -> '` + key + `' ->> 'from')` + cast + ` ` + after(key) + ` ORDER BY r.at, r.id LIMIT 1)
            ELSE ` + column + ` END`
	}
	seen := `COALESCE(ev.first_seen_at, (SELECT min(r.at) FROM event_revisions r
            WHERE r.event_id = ev.id AND r.changes -> 'status' ->> 'to' = 'active'))`
	where := `WHERE ` + seen + ` <= ` + at
	if statuses != "" {
		where += ` AND (ev.status = ANY(` + statuses + `) OR EXISTS (SELECT 1 ` + after("status") + `))`
	}
	return `SELECT ev.id, ev.source_id, ev.source_event_id, ev.type, ev.kind,
       ` + then("status", "ev.status", "") + ` AS status,
       ` + then("severity", "ev.severity", "") + ` AS severity,
       ` + then("sourceSeverity", "ev.source_severity", "") + ` AS source_severity,
       ` + then("title", "ev.title", "") + ` AS title,
       ev.summary, ev.geom, ev.centroid, ev.started_at, ev.observed_at,
       COALESCE((SELECT max(r.at) FROM event_revisions r WHERE r.event_id = ev.id AND r.at <= ` + at + `), ` + seen + `) AS updated_at,
       ` + then("endedAt", "ev.ended_at", "::timestamptz") + ` AS ended_at,
       ev.fetched_at, ev.url, ev.attrs, ev.first_seen_at
FROM events ev
` + where + ``
}
