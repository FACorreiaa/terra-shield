package events

import (
	"net/http"
	"net/url"
	"time"

	"github.com/labstack/echo/v5"

	"shield/internal/domain"
	"shield/internal/httpx"
)

const (
	// ReplayWindow is how far back replay reaches: resolved events are
	// kept 90 days (ADR 26), so further back the map would be missing
	// what had ended.
	ReplayWindow = 90 * 24 * time.Hour
	// replaySkew is how far ahead a client's clock may be, as on
	// /v1/changes.
	replaySkew = time.Minute
	// replayMaxAge: a past minute changes only when rows are deleted or
	// revisions move (MeteoAlarm updates), so it is cached longer than
	// the live list. A minute within replaySettle of now may still be
	// filling (rows and revisions carry their transaction's start and
	// commit later), so it is cached like the live list.
	replayMaxAge = 5 * time.Minute
	replaySettle = 2 * time.Minute

	// CodeReplayTooOld and CodeReplayFuture are the error codes of an
	// `at` out of range, for clients to word.
	CodeReplayTooOld = "replay_too_old"
	CodeReplayFuture = "replay_future"
)

// ParseReplayQuery validates GET /v1/replay (ADR 39): `at` (RFC 3339,
// required, rounded down to the minute, at most ReplayWindow back and
// not ahead of now by more than a minute, which reads as now) and the
// filters of /v1/events. Replay lists what was active at `at`, so
// `status` may only be empty or "active". It is exported for the
// agent's tools, so they and the API share defaults and bounds.
func ParseReplayQuery(v url.Values, now time.Time) (domain.ReplayQuery, error) {
	raw := v.Get("at")
	if raw == "" {
		return domain.ReplayQuery{}, httpx.BadRequest("at is required (RFC 3339)")
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return domain.ReplayQuery{}, httpx.BadRequest("at must be an RFC 3339 time")
	}
	if at.After(now.Add(replaySkew)) {
		return domain.ReplayQuery{}, &httpx.Error{Status: http.StatusBadRequest, Code: CodeReplayFuture, Reason: "at must not be in the future"}
	}
	if at.After(now) {
		at = now // within the skew: now
	}
	at = at.UTC().Truncate(time.Minute)
	if at.Before(now.Add(-ReplayWindow)) {
		return domain.ReplayQuery{}, &httpx.Error{Status: http.StatusBadRequest, Code: CodeReplayTooOld, Reason: "replay goes back 90 days"}
	}
	if s := v.Get("status"); s != "" && s != string(domain.StatusActive) {
		return domain.ReplayQuery{}, httpx.BadRequest("replay lists what was active at `at`: status may only be active")
	}
	p, err := parseListParams(v)
	if err != nil {
		return domain.ReplayQuery{}, err
	}
	p.query.AsOf = &at
	return domain.ReplayQuery{Query: p.query, Zoom: p.zoom}, nil
}

func (f *Feature) replay(c *echo.Context) error {
	if f.events == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	rq, err := ParseReplayQuery(c.Request().URL.Query(), f.now())
	if err != nil {
		return err
	}
	age := replayMaxAge
	if f.now().Sub(*rq.Query.AsOf) < replaySettle {
		age = maxAge
	}
	return f.respond(c, listParams{query: rq.Query, zoom: rq.Zoom}, rq.Query.AsOf, age)
}
