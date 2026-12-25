// Package events serves the event API (S2.2): GET /v1/events, the map's
// main query.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"shield/internal/domain"
	"shield/internal/httpx"
	"shield/internal/server"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

// Repository reads stored events. store.EventRepository is one.
type Repository interface {
	// List returns events matching q and whether more matched than q.Limit.
	List(ctx context.Context, q domain.EventQuery) ([]domain.EventRecord, bool, error)
	// Detail returns one event, or domain.ErrNotFound.
	Detail(ctx context.Context, id uuid.UUID) (domain.EventDetail, error)
	// FirstSeen returns when Shield first saw any event it still holds, or
	// the zero time when it has seen none.
	FirstSeen(ctx context.Context) (time.Time, error)
	// ConflictDeaths adds up the deaths behind the conflicts matching q,
	// however many q.Limit lists. ok is false before the deaths known only
	// by country have ever loaded.
	ConflictDeaths(ctx context.Context, q domain.EventQuery) (d domain.ConflictDeaths, ok bool, err error)
}

const (
	// maxAge stays below the shortest poll interval (ADR 16).
	maxAge = 15 * time.Second
	// clusterBelowZoom: from this zoom up, every event is drawn on its own.
	clusterBelowZoom = 6
	// clusterFetchLimit bounds what one clustered view reads. The world has
	// a few thousand active events at most; beyond this the view is marked
	// truncated rather than read without bound.
	clusterFetchLimit = 10_000

	mimeGeoJSON = "application/geo+json"
	mimeJSON    = "application/json"
)

// Feature mounts the event routes.
type Feature struct {
	events Repository // nil when no database is configured (routes command)
	now    func() time.Time
}

// New builds the feature on a Repository.
func New(events Repository) *Feature {
	return &Feature{events: events, now: time.Now}
}

// Name implements server.Feature.
func (*Feature) Name() string { return "events" }

// Register implements server.Feature.
func (f *Feature) Register(r *server.Routes) error {
	r.V1.GET("/events", f.list)
	r.V1.GET("/events/:id", f.detail)
	r.V1.GET("/replay", f.replay)
	return nil
}

func (f *Feature) detail(c *echo.Context) error {
	if f.events == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return httpx.BadRequest("id must be a UUID")
	}
	d, err := f.events.Detail(c.Request().Context(), id)
	if errors.Is(err, domain.ErrNotFound) {
		return httpx.NotFound("event not found")
	}
	if err != nil {
		return err
	}
	body, err := json.Marshal(toWireDetail(&d, f.now()))
	if err != nil {
		return err
	}
	return httpx.Cached(c, mimeJSON, body, httpx.ETag(body), maxAge)
}

func (f *Feature) list(c *echo.Context) error {
	if f.events == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	p, err := parseListParams(c.Request().URL.Query())
	if err != nil {
		return err
	}
	return f.respond(c, p, replayMark{}, maxAge)
}

// respond answers a list or a replay (mark.AsOf set) with JSON or GeoJSON.
func (f *Feature) respond(c *echo.Context, p listParams, mark replayMark, maxAge time.Duration) error {
	c.Response().Header().Add("Vary", "Accept")
	if wantsGeoJSON(c.Request().Header.Get("Accept")) {
		return f.listGeoJSON(c, p, mark, maxAge)
	}

	q := p.query
	clustered := p.zoom != nil && *p.zoom < clusterBelowZoom
	if clustered {
		q.Limit = clusterFetchLimit
	}
	recs, truncated, err := f.events.List(c.Request().Context(), q)
	if err != nil {
		return err
	}

	page := eventPage{Clusters: []Cluster{}}
	singles := recs
	if clustered {
		var clusters []Cluster
		clusters, singles = cluster(recs, *p.zoom)
		if clusters != nil {
			page.Clusters = clusters
		}
		if len(singles) > p.query.Limit {
			singles, truncated = singles[:p.query.Limit], true
		}
	}
	page.Events = toWireList(singles)
	page.Truncated = truncated
	if isConflictLayer(&p.query) {
		d, ok, err := f.events.ConflictDeaths(c.Request().Context(), p.query)
		if err != nil {
			return err
		}
		if ok {
			page.ConflictDeaths = toWireDeaths(d)
		}
	}
	if mark.AsOf != nil {
		page.replayMark = mark
		for i := range page.Events {
			page.Events[i].GeometryCurrent = true
		}
	}

	etagSource, err := json.Marshal(page)
	if err != nil {
		return err
	}
	body, err := json.Marshal(eventList{eventPage: page, GeneratedAt: f.now().UTC()})
	if err != nil {
		return err
	}
	return httpx.Cached(c, mimeJSON, body, httpx.ETag(etagSource), maxAge)
}

// isConflictLayer: q asks for the live conflicts layer, over a view or a
// country. Only then can the deaths be added up: those known only by
// country have no severity, distance or day to filter by.
func isConflictLayer(q *domain.EventQuery) bool {
	return slices.Equal(q.Types, []domain.EventType{domain.TypeConflict}) &&
		slices.Equal(q.Statuses, []domain.Status{domain.StatusActive}) &&
		(len(q.Kinds) == 0 || slices.Contains(q.Kinds, domain.KindObserved)) &&
		len(q.Severities) == 0 && len(q.Sources) == 0 &&
		q.Near == nil && q.Since == nil && q.Until == nil && q.AsOf == nil
}

func (f *Feature) listGeoJSON(c *echo.Context, p listParams, mark replayMark, maxAge time.Duration) error {
	q := p.query
	q.Geometry = true
	if p.zoom != nil {
		q.SimplifyDegrees = simplifyTolerance(*p.zoom)
	}
	recs, truncated, err := f.events.List(c.Request().Context(), q)
	if err != nil {
		return err
	}
	fc := featureCollection{Type: "FeatureCollection", Features: make([]feature, 0, len(recs)), Truncated: truncated, replayMark: mark}
	for i := range recs {
		ev := FromRecord(&recs[i])
		ev.GeometryCurrent = mark.AsOf != nil
		fc.Features = append(fc.Features, feature{Type: "Feature", ID: ev.ID, Geometry: recs[i].Geometry, Properties: ev})
	}
	body, err := json.Marshal(fc)
	if err != nil {
		return err
	}
	return httpx.Cached(c, mimeGeoJSON, body, httpx.ETag(body), maxAge)
}

// simplifyTolerance is half a screen pixel, in degrees, at zoom: detail
// finer than that cannot be drawn.
func simplifyTolerance(zoom int) float64 {
	return 360 / (256 * float64(uint64(1)<<uint(zoom))) / 2
}

// wantsGeoJSON: GeoJSON only when Accept weighs it above plain JSON. JSON
// is the default for */*, for no Accept, and for a tie: generated clients
// list both types of this operation with equal weight.
func wantsGeoJSON(accept string) bool {
	return httpx.Negotiate(accept, mimeJSON, mimeGeoJSON) == mimeGeoJSON
}
