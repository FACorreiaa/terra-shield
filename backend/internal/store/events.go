package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"shield/internal/domain"
	"shield/internal/store/eventsdb"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventRepository writes normalized events.
type EventRepository struct {
	pool *pgxpool.Pool
}

// NewEventRepository builds an EventRepository.
func NewEventRepository(pool *pgxpool.Pool) *EventRepository {
	return &EventRepository{pool: pool}
}

// Upsert writes one source's events in a single transaction and returns how
// many were inserted or changed. Unchanged events cost no writes; changed
// ones get their countries reassigned (ADR 4), move the stream cursor and
// notify the API pods at commit.
func (r *EventRepository) Upsert(ctx context.Context, sourceID string, events []domain.Event) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	if err := q.LockEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("lock event changes: %w", err)
	}

	changed := 0
	horizon := time.Now().Add(-domain.ResolvedRetention)
	for i := range events {
		ok, err := upsertOne(ctx, q, sourceID, &events[i], horizon)
		if err != nil {
			return 0, err
		}
		if ok {
			changed++
		}
	}
	if changed > 0 {
		if err := q.NotifyEventChanges(ctx); err != nil {
			return 0, fmt.Errorf("notify event changes: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return changed, nil
}

// adoptSuperseded carries a new version's history on from the warnings it
// replaces (MeteoAlarm): their revisions move onto it, and the change
// across versions is recorded as one of its own: a severity change, and
// a status change, when every one it replaces had ended and it is active
// again, or when one was active and it arrives ended (the warning ended
// with this version; /v1/changes reports it and replay ends it here).
func adoptSuperseded(ctx context.Context, q *eventsdb.Queries, sourceID string, id uuid.UUID, e *domain.Event, prior eventsdb.SupersededRow) error {
	if err := q.AdoptSupersededRevisions(ctx, eventsdb.AdoptSupersededRevisionsParams{
		EventID: id, SourceID: sourceID, Supersedes: e.Supersedes,
	}); err != nil {
		return err
	}
	active := e.Status == domain.StatusActive
	if prior.Severity == "" || (!active && !prior.AnyActive) {
		return nil // nothing stored to carry on, or ended before and after
	}
	changes := map[string]any{}
	if prior.Severity != e.Severity {
		changes["severity"] = map[string]any{"from": prior.Severity, "to": e.Severity}
	}
	switch {
	case active && !prior.AnyActive:
		changes["status"] = map[string]any{"from": string(domain.StatusResolved), "to": string(domain.StatusActive)}
	case !active:
		changes["status"] = map[string]any{"from": string(domain.StatusActive), "to": string(e.Status)}
		if e.EndedAt != nil {
			changes["endedAt"] = map[string]any{"from": nil, "to": e.EndedAt}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	changes["supersedes"] = e.Supersedes
	body, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return q.InsertEventRevision(ctx, eventsdb.InsertEventRevisionParams{EventID: id, Changes: body})
}

// upsertOne writes one event. A new event already past retention (a
// resolved event a feed still lists long after it ended) is not inserted:
// the purge would delete it again within the hour, under a new id.
func upsertOne(ctx context.Context, q *eventsdb.Queries, sourceID string, e *domain.Event, horizon time.Time) (bool, error) {
	attrs := e.Attrs
	if attrs == nil {
		attrs = map[string]any{}
	}
	attrsJSON, err := json.Marshal(attrs)
	if err != nil {
		return false, fmt.Errorf("event %s/%s attrs: %w", sourceID, e.SourceEventID, err)
	}
	key := eventsdb.EventSnapshotParams{SourceID: sourceID, SourceEventID: e.SourceEventID}
	before, err := q.EventSnapshot(ctx, key)
	existed := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("snapshot event %s/%s: %w", sourceID, e.SourceEventID, err)
	}
	if !existed && domain.PastRetention(e, horizon) {
		return false, nil
	}
	// A new version of warnings it replaces: what they were, read before
	// it is written, to record the change across versions.
	var prior eventsdb.SupersededRow
	if !existed && len(e.Supersedes) > 0 {
		prior, err = q.Superseded(ctx, eventsdb.SupersededParams{SourceID: sourceID, Supersedes: e.Supersedes})
		if err != nil {
			return false, fmt.Errorf("superseded %s/%s: %w", sourceID, e.SourceEventID, err)
		}
	}

	id, err := q.UpsertEvent(ctx, eventsdb.UpsertEventParams{
		SourceID:       sourceID,
		SourceEventID:  e.SourceEventID,
		Type:           string(e.Type),
		Kind:           string(e.Kind),
		Status:         string(e.Status),
		Severity:       e.Severity,
		SourceSeverity: nonEmpty(e.SourceSeverity),
		Title:          e.Title,
		Summary:        nonEmpty(e.Summary),
		Geom:           string(e.Geometry),
		PositionLon:    positionPart(e.Position, 0),
		PositionLat:    positionPart(e.Position, 1),
		StartedAt:      e.StartedAt,
		ObservedAt:     e.ObservedAt,
		UpdatedAt:      e.UpdatedAt,
		EndedAt:        e.EndedAt,
		Url:            nonEmpty(e.URL),
		Attrs:          attrsJSON,
		Supersedes:     e.Supersedes,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // unchanged
	}
	if err != nil {
		return false, fmt.Errorf("upsert event %s/%s: %w", sourceID, e.SourceEventID, err)
	}
	if existed {
		if err := recordRevision(ctx, q, key, &before); err != nil {
			return false, fmt.Errorf("revision %s/%s: %w", sourceID, e.SourceEventID, err)
		}
	} else if len(e.Supersedes) > 0 {
		if err := adoptSuperseded(ctx, q, sourceID, id, e, prior); err != nil {
			return false, fmt.Errorf("revision %s/%s: %w", sourceID, e.SourceEventID, err)
		}
	}
	if err := q.ClearEventCountries(ctx, id); err != nil {
		return false, err
	}
	if len(e.CountryRule.Listed) > 0 {
		if err := q.AssignListedEventCountries(ctx, eventsdb.AssignListedEventCountriesParams{EventID: id, Iso2s: e.CountryRule.Listed}); err != nil {
			return false, fmt.Errorf("assign listed countries %s/%s: %w", sourceID, e.SourceEventID, err)
		}
		return true, nil
	}
	if err := q.AssignEventCountries(ctx, eventsdb.AssignEventCountriesParams{
		EventID: id, Issuer: e.CountryRule.Issuer, MinShare: e.CountryRule.MinShare,
	}); err != nil {
		return false, fmt.Errorf("assign countries %s/%s: %w", sourceID, e.SourceEventID, err)
	}
	return true, nil
}

// KnownQuakes reports, for each quake, whether sourceID already stores
// the same earthquake (active or ended) within m. Two networks report one
// earthquake a few seconds, kilometers and tenths of magnitude apart.
func (r *EventRepository) KnownQuakes(ctx context.Context, sourceID string, quakes []domain.QuakeOrigin, m domain.QuakeMatch) ([]bool, error) {
	out := make([]bool, len(quakes))
	if len(quakes) == 0 {
		return out, nil
	}
	p := eventsdb.KnownQuakesParams{
		SourceID: sourceID, Seconds: m.Within.Seconds(), Meters: m.Meters, MagDelta: m.MagDelta,
		Times: make([]time.Time, len(quakes)), Lons: make([]float64, len(quakes)),
		Lats: make([]float64, len(quakes)), Mags: make([]float64, len(quakes)),
	}
	for i, q := range quakes {
		p.Times[i], p.Lons[i], p.Lats[i], p.Mags[i] = q.At, q.Lon, q.Lat, q.Mag
	}
	idx, err := eventsdb.New(r.pool).KnownQuakes(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("known quakes: %w", err)
	}
	for _, i := range idx {
		out[i-1] = true
	}
	return out, nil
}

// ActiveIDs lists the source event ids of a source's active events.
func (r *EventRepository) ActiveIDs(ctx context.Context, sourceID string) ([]string, error) {
	return eventsdb.New(r.pool).ActiveEventIDs(ctx, sourceID)
}

// ActiveStarts maps each of a source's active events to its start (zero
// when it has none).
func (r *EventRepository) ActiveStarts(ctx context.Context, sourceID string) (map[string]time.Time, error) {
	rows, err := eventsdb.New(r.pool).ActiveEventStarts(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		var at time.Time
		if row.StartedAt != nil {
			at = row.StartedAt.UTC()
		}
		out[row.SourceEventID] = at
	}
	return out, nil
}

// ActiveObserved maps each of a source's active events to when it was
// last observed.
func (r *EventRepository) ActiveObserved(ctx context.Context, sourceID string) (map[string]time.Time, error) {
	rows, err := eventsdb.New(r.pool).ActiveEventObserved(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		out[row.SourceEventID] = row.ObservedAt.UTC()
	}
	return out, nil
}

// ActiveIDsWithAttr lists the source event ids of a source's active events
// whose attrs[key] equals value.
func (r *EventRepository) ActiveIDsWithAttr(ctx context.Context, sourceID, key, value string) ([]string, error) {
	return eventsdb.New(r.pool).ActiveEventIDsWithAttr(ctx, eventsdb.ActiveEventIDsWithAttrParams{
		SourceID: sourceID, AttrKey: key, AttrValue: value,
	})
}

// Resolve ends active events their source no longer lists, at the time
// given. Each gets a revision and moves the stream cursor, as an update
// would; events already resolved or unknown are skipped. It returns how
// many changed.
func (r *EventRepository) Resolve(ctx context.Context, sourceID string, sourceEventIDs []string, at time.Time) (int, error) {
	return r.resolve(ctx, sourceID, sourceEventIDs, func(string) time.Time { return at })
}

// resolveBatch is how many events one transaction ends, as retention
// deletes (ADR 26): a large sweep reaches stream subscribers in parts.
const resolveBatch = 200

// ResolveEach ends active events as Resolve does, each at its own time.
func (r *EventRepository) ResolveEach(ctx context.Context, sourceID string, ends map[string]time.Time) (int, error) {
	ids := make([]string, 0, len(ends))
	for id := range ends {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return r.resolve(ctx, sourceID, ids, func(id string) time.Time { return ends[id] })
}

func (r *EventRepository) resolve(ctx context.Context, sourceID string, ids []string, at func(string) time.Time) (int, error) {
	changed := 0
	for batch := range slices.Chunk(ids, resolveBatch) {
		n, err := r.resolveTx(ctx, sourceID, batch, at)
		changed += n
		if err != nil {
			return changed, err
		}
	}
	return changed, nil
}

func (r *EventRepository) resolveTx(ctx context.Context, sourceID string, sourceEventIDs []string, endAt func(string) time.Time) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	if err := q.LockEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("lock event changes: %w", err)
	}
	changed := 0
	for _, id := range sourceEventIDs {
		key := eventsdb.EventSnapshotParams{SourceID: sourceID, SourceEventID: id}
		before, err := q.EventSnapshot(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("snapshot event %s/%s: %w", sourceID, id, err)
		}
		at := endAt(id)
		n, err := q.ResolveEvent(ctx, eventsdb.ResolveEventParams{SourceID: sourceID, SourceEventID: id, EndedAt: &at})
		if err != nil {
			return 0, fmt.Errorf("resolve event %s/%s: %w", sourceID, id, err)
		}
		if n == 0 {
			continue
		}
		if err := recordRevision(ctx, q, key, &before); err != nil {
			return 0, fmt.Errorf("revision %s/%s: %w", sourceID, id, err)
		}
		changed++
	}
	if changed > 0 {
		if err := q.NotifyEventChanges(ctx); err != nil {
			return 0, fmt.Errorf("notify event changes: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return changed, nil
}

// ResolveExpired resolves a source's active events whose attrs.expiresAt
// has passed, at now: the expiry sweep for warnings whose feed stopped
// listing them, or failed, before they ended.
func (r *EventRepository) ResolveExpired(ctx context.Context, sourceID string, now time.Time) (int, error) {
	ids, err := eventsdb.New(r.pool).ExpiredActiveEventIDs(ctx, eventsdb.ExpiredActiveEventIDsParams{SourceID: sourceID, Now: now})
	if err != nil {
		return 0, fmt.Errorf("expired events: %w", err)
	}
	return r.Resolve(ctx, sourceID, ids, now)
}

// Delete removes events a source has retracted (a USGS "deleted" event is a
// false detection, not a resolved one). Each leaves a tombstone so stream
// clients drop it too.
func (r *EventRepository) Delete(ctx context.Context, sourceID string, sourceEventIDs []string) (int, error) {
	if len(sourceEventIDs) == 0 {
		return 0, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	if err := q.LockEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("lock event changes: %w", err)
	}
	ids, err := q.DeleteEvents(ctx, eventsdb.DeleteEventsParams{SourceID: sourceID, SourceEventIds: sourceEventIDs})
	if err != nil {
		return 0, fmt.Errorf("delete events: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if err := q.InsertEventTombstones(ctx, ids); err != nil {
		return 0, fmt.Errorf("event tombstones: %w", err)
	}
	if err := q.NotifyEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("notify event changes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// PurgeResolved deletes up to limit resolved events that ended before
// `before`, oldest first, with their revisions and countries. Each leaves
// a tombstone, so stream clients holding one drop it. It returns how many
// were deleted; fewer than limit means none are left.
func (r *EventRepository) PurgeResolved(ctx context.Context, before time.Time, limit int) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	if err := q.LockEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("lock event changes: %w", err)
	}
	ids, err := q.ExpiredResolvedEventIDs(ctx, eventsdb.ExpiredResolvedEventIDsParams{Before: before, MaxRows: int32(min(limit, 10_000))})
	if err != nil {
		return 0, fmt.Errorf("expired resolved events: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if ids, err = q.DeleteEventsByID(ctx, ids); err != nil {
		return 0, fmt.Errorf("delete events: %w", err)
	}
	if err := q.InsertEventTombstones(ctx, ids); err != nil {
		return 0, fmt.Errorf("event tombstones: %w", err)
	}
	if err := q.NotifyEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("notify event changes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// PruneTombstones deletes tombstones written before `before` and raises
// the stream floor to the newest one removed, in one transaction: a
// cursor below the floor can no longer be resumed (it would miss a
// removal) and is told to reload. Under the change lock, so a pruned
// tombstone is always one every hub has already read past.
func (r *EventRepository) PruneTombstones(ctx context.Context, before time.Time) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := eventsdb.New(tx)
	if err := q.LockEventChanges(ctx); err != nil {
		return 0, fmt.Errorf("lock event changes: %w", err)
	}
	res, err := q.PruneEventTombstones(ctx, before)
	if err != nil {
		return 0, fmt.Errorf("prune tombstones: %w", err)
	}
	if res.Removed == 0 {
		return 0, nil
	}
	if err := q.RaiseStreamFloor(ctx, res.MaxSeq); err != nil {
		return 0, fmt.Errorf("raise stream floor: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(res.Removed), nil
}

// recordRevision writes what changed in an existing event, if a user
// would notice it.
func recordRevision(ctx context.Context, q *eventsdb.Queries, key eventsdb.EventSnapshotParams, before *eventsdb.EventSnapshotRow) error {
	after, err := q.EventSnapshot(ctx, key)
	if err != nil {
		return err
	}
	changes := revisionChanges(before, &after)
	if len(changes) == 0 {
		return nil
	}
	body, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return q.InsertEventRevision(ctx, eventsdb.InsertEventRevisionParams{EventID: after.ID, Changes: body})
}

// positionPart is one coordinate of an event's position, nil without one.
func positionPart(p *[2]float64, i int) *float64 {
	if p == nil {
		return nil
	}
	v := p[i]
	return &v
}
