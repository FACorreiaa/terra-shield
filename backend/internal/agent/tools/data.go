package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"shield/internal/agent/llm"
	"shield/internal/aircraft"
	"shield/internal/domain"
	aircraftfeature "shield/internal/features/aircraft"
	"shield/internal/features/bases"
	"shield/internal/features/changes"
	"shield/internal/features/countries"
	"shield/internal/features/events"
	"shield/internal/features/fires"
	"shield/internal/features/historic"
	"shield/internal/features/params"
	"shield/internal/features/sources"
	"shield/internal/sources/adsblol"
)

// Deps are the repositories the data tools read, the same ones the HTTP
// API is built with (internal/features). A nil one makes its tools answer
// "not available".
type Deps struct {
	Events    events.Repository
	Countries countries.Repository
	Changes   changes.Repository
	Fires     fires.Repository
	Sources   sources.Lister
	Aircraft  aircraftfeature.Finder
	Bases     bases.Repository
	Historic  historic.Repository
	Now       func() time.Time
}

const (
	defaultEvents   = 20
	maxEvents       = 50
	defaultChanges  = 30
	maxDetections   = 200    // listed
	countDetections = 25_000 // counted: what the map reads for one view
	maxPlaces       = 100
	maxAircraft     = 100
	summaryChars    = 280
	sourcesCacheTTL = 5 * time.Minute
)

var errUnavailable = errors.New("not available")

// data holds the data tools' dependencies and a short cache of the
// sources list, which every result's credits come from.
type data struct {
	d Deps

	mu       sync.Mutex
	srcAt    time.Time
	srcByID  map[string]domain.SourceStatus
	srcOrder []domain.SourceStatus
}

// DataTools returns the read-only tools, in their fixed order.
func DataTools(d Deps) []Tool {
	if d.Now == nil {
		d.Now = time.Now
	}
	x := &data{d: d}
	return []Tool{
		x.searchEvents(), x.getEvent(), x.listCountries(), x.countrySummary(), x.whatChanged(),
		x.heatDetections(), x.aircraftInView(), x.militaryBases(), x.historicSites(), x.dataSources(),
	}
}

// --- shared inputs and outputs ---

func allTypes() []string {
	var out []string
	for _, c := range domain.Categories() {
		for _, t := range c.Types() {
			out = append(out, string(t))
		}
	}
	return out
}

func categoryNames() []string {
	var out []string
	for _, c := range domain.Categories() {
		out = append(out, string(c))
	}
	return out
}

var (
	severityNames = []string{"minor", "moderate", "severe", "extreme", "unknown"}
	bboxSchema    = llm.Array("Bounding box [west, south, east, north] in degrees (WGS 84). west > east crosses the antimeridian.", llm.Number(""))
)

func bboxValue(b []float64) (string, error) {
	if len(b) != 4 {
		return "", inputErr("bbox must be [west, south, east, north]")
	}
	parts := make([]string, 4)
	for i, f := range b {
		parts[i] = strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strings.Join(parts, ","), nil
}

// event is one event as the model reads it: no geometry, a short summary.
type event struct {
	ID             string     `json:"id"`
	Type           string     `json:"type"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	Severity       string     `json:"severity"`
	SourceSeverity string     `json:"sourceSeverity,omitempty"`
	Title          string     `json:"title"`
	Summary        string     `json:"summary,omitempty"`
	Source         string     `json:"source"`
	Countries      []string   `json:"countries,omitempty"`
	Position       [2]float64 `json:"position"` // lon, lat
	DistanceKm     *float64   `json:"distanceKm,omitempty"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	EndedAt        *time.Time `json:"endedAt,omitempty"`
	URL            string     `json:"url,omitempty"`
}

func fromRecord(r *domain.EventRecord) event {
	pos := [2]float64{r.Longitude, r.Latitude}
	if r.Position != nil {
		pos = *r.Position
	}
	e := event{
		ID: r.ID, Type: string(r.Type), Kind: string(r.Kind), Status: string(r.Status),
		Severity: r.Severity, SourceSeverity: r.SourceSeverity, Title: r.Title,
		Summary: clip(r.Summary, summaryChars), Source: r.SourceID, Position: pos,
		DistanceKm: r.DistanceKm, StartedAt: r.StartedAt, UpdatedAt: r.UpdatedAt, EndedAt: r.EndedAt, URL: r.URL,
	}
	if r.Type == domain.TypeConflict {
		// A conflict record ends when Shield stops showing it (its window
		// ran out), not when the fighting did: never offer that date.
		e.EndedAt = nil
	}
	for _, c := range r.Countries {
		e.Countries = append(e.Countries, c.ISO2)
	}
	return e
}

// citable is what a citation needs of e.
func (e *event) citable() domain.AgentEvent {
	c := domain.AgentEvent{ID: e.ID, Type: domain.EventType(e.Type), Title: clip(e.Title, 200), StartedAt: e.StartedAt, UpdatedAt: e.UpdatedAt}
	if c.Type == domain.TypeConflict {
		c.Summary = clip(e.Summary, 200)
	}
	return c
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// credit is a source's required attribution.
type credit struct {
	Source      string `json:"source"`
	Name        string `json:"name"`
	Attribution string `json:"attribution,omitempty"`
	License     string `json:"license,omitempty"`
}

func (x *data) sources(ctx context.Context) ([]domain.SourceStatus, map[string]domain.SourceStatus) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.d.Sources == nil {
		return nil, nil
	}
	if x.srcByID != nil && x.d.Now().Sub(x.srcAt) < sourcesCacheTTL {
		return x.srcOrder, x.srcByID
	}
	list, err := x.d.Sources.List(ctx)
	if err != nil {
		return x.srcOrder, x.srcByID // stale beats none; nil if never read
	}
	x.srcOrder, x.srcByID, x.srcAt = list, make(map[string]domain.SourceStatus, len(list)), x.d.Now()
	for i := range list {
		x.srcByID[list[i].ID] = list[i]
	}
	return x.srcOrder, x.srcByID
}

func (x *data) credits(ctx context.Context, ids ...string) []credit {
	_, byID := x.sources(ctx)
	var out []credit
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		c := credit{Source: id, Name: id}
		if s, ok := byID[id]; ok {
			c.Name, c.Attribution, c.License = s.Name, s.Attribution, s.License
		}
		out = append(out, c)
	}
	return out
}

// --- search_events ---

type searchInput struct {
	Types        []string  `json:"types"`
	Categories   []string  `json:"categories"`
	Severities   []string  `json:"severities"`
	Kinds        []string  `json:"kinds"`
	Statuses     []string  `json:"statuses"`
	Sources      []string  `json:"sources"`
	Country      *string   `json:"country"`
	Near         []float64 `json:"near"`
	RadiusKm     *float64  `json:"radiusKm"`
	BBox         []float64 `json:"bbox"`
	Since        *string   `json:"since"`
	Until        *string   `json:"until"`
	StartedSince *string   `json:"startedSince"`
	Sort         *string   `json:"sort"`
	Limit        *int      `json:"limit"`
}

func (x *data) searchEvents() Tool {
	return Tool{
		Name: "search_events",
		Description: "Find hazard events (earthquakes, storms, floods, warnings, forecasts, ...) by type, severity, kind, place and time. " +
			"With no types or categories it returns every hazard type, but never armed conflicts or volcanic ash: those are opt-in and must be named in types or categories. " +
			"Results are most severe first (or nearest first with near), active only unless statuses says otherwise. Each event has an id to cite and to open. " +
			"For events in the last N hours or days use startedSince, not since: since also matches older events that are still active. " +
			"For the strongest earthquakes sort by magnitude; for the latest or recent events sort by newest. " +
			"A warning or forecast that has not begun counts from its last update in startedSince and newest. " +
			"A resolved conflict record is one Shield no longer shows: date it by startedAt, never as ended or resolved on a date. " +
			"For how many died in a conflict, search conflicts alone, by country, bbox or neither, with no other filter: " +
			"only then does the result carry conflictDeaths. Never add up the events' own deaths.",
		Kind: KindData,
		Input: llm.Object(
			llm.Field("types", llm.Optional(llm.Array("Event types.", llm.String("", allTypes()...)))),
			llm.Field("categories", llm.Optional(llm.Array("Categories, each standing for its types.", llm.String("", categoryNames()...)))),
			llm.Field("severities", llm.Optional(llm.Array("Shield severity levels.", llm.String("", severityNames...)))),
			llm.Field("kinds", llm.Optional(llm.Array("observed, warning, forecast or detection.", llm.String("", "observed", "warning", "forecast", "detection")))),
			llm.Field("statuses", llm.Optional(llm.Array("Default active only.", llm.String("", "active", "resolved")))),
			llm.Field("sources", llm.Optional(llm.Array("Source ids (see data_sources).", llm.String("")))),
			llm.Field("country", llm.Optional(llm.String("ISO 3166-1 alpha-2; events in the country or just offshore."))),
			llm.Field("near", llm.Optional(llm.Array("A point [lon, lat]; events within radiusKm, nearest first.", llm.Number("")))),
			llm.Field("radiusKm", llm.Optional(llm.Number("Radius for near, 1 to 1000 km; default 100."))),
			llm.Field("bbox", llm.Optional(bboxSchema)),
			llm.Field("since", llm.Optional(llm.String("RFC 3339; events going on at or after this time, whenever they started."))),
			llm.Field("until", llm.Optional(llm.String("RFC 3339; events that started before this time."))),
			llm.Field("startedSince", llm.Optional(llm.String("RFC 3339; only events that started at or after this time."))),
			llm.Field("sort", llm.Optional(llm.String("Default severity, or distance with near. magnitude is for earthquakes.", sortNewest, sortMagnitude))),
			llm.Field("limit", llm.Optional(llm.Integer("1 to 50; default 20."))),
		),
		Run: func(ctx context.Context, t *Turn, input json.RawMessage) (any, error) {
			if x.d.Events == nil {
				return nil, errUnavailable
			}
			var in searchInput
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			v := url.Values{}
			setList(v, "type", in.Types)
			setList(v, "category", in.Categories)
			setList(v, "severity", in.Severities)
			setList(v, "kind", in.Kinds)
			setList(v, "status", in.Statuses)
			setList(v, "source", in.Sources)
			setStr(v, "country", in.Country)
			setStr(v, "since", in.Since)
			setStr(v, "until", in.Until)
			if in.Near != nil {
				if len(in.Near) != 2 {
					return nil, inputErr("near must be [lon, lat]")
				}
				v.Set("near", fmt.Sprintf("%g,%g", in.Near[0], in.Near[1]))
				if in.RadiusKm != nil {
					v.Set("radiusKm", strconv.FormatFloat(*in.RadiusKm, 'f', -1, 64))
				}
			} else if in.RadiusKm != nil {
				return nil, inputErr("radiusKm needs near")
			}
			if in.BBox != nil {
				s, err := bboxValue(in.BBox)
				if err != nil {
					return nil, err
				}
				v.Set("bbox", s)
			}
			limit := defaultEvents
			if in.Limit != nil {
				if *in.Limit < 1 || *in.Limit > maxEvents {
					return nil, inputErr("limit must be from 1 to %d", maxEvents)
				}
				limit = *in.Limit
			}
			var started *time.Time
			if in.StartedSince != nil && strings.TrimSpace(*in.StartedSince) != "" {
				at, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.StartedSince))
				if err != nil {
					return nil, inputErr("startedSince must be an RFC 3339 time")
				}
				started = &at
			}
			order := ""
			if in.Sort != nil {
				order = *in.Sort
			}
			if order != "" && order != sortNewest && order != sortMagnitude {
				return nil, inputErr("sort must be %s or %s", sortNewest, sortMagnitude)
			}
			// The store neither filters on the start alone nor sorts this
			// way, so read as much as the API allows and do both here.
			pick := started != nil || order != ""
			v.Set("limit", strconv.Itoa(limit))
			if pick {
				v.Set("limit", strconv.Itoa(scanEvents))
			}
			q, err := events.ParseQuery(v)
			if err != nil {
				return nil, err
			}
			recs, more, err := x.d.Events.List(ctx, q)
			if err != nil {
				return nil, err
			}
			partial := ""
			if pick {
				if more {
					partial = fmt.Sprintf("Only the %d most severe matches were looked through, so others may belong here: narrow the types, the place or the time, or say the list may be incomplete.", len(recs))
					if in.Near != nil {
						partial = strings.Replace(partial, "most severe", "nearest", 1)
					}
				}
				recs = pickEvents(recs, started, order, x.d.Now())
				if len(recs) > limit {
					recs, more = recs[:limit], true
				}
			}
			out := make([]event, 0, len(recs))
			var srcIDs []string
			for i := range recs {
				out = append(out, fromRecord(&recs[i]))
				srcIDs = append(srcIDs, recs[i].SourceID)
			}
			deaths, noDeaths, err := x.conflictDeaths(ctx, &q, started != nil)
			if err != nil {
				return nil, err
			}
			if deaths != nil {
				srcIDs = append(srcIDs, onlySource[domain.TypeConflict])
			}
			notCovered := x.notCovered(ctx, q.Types)
			shown := 0
			res := fit(out, func(items []event, cut bool) any {
				shown = len(items)
				return struct {
					Events     []event      `json:"events"`
					More       bool         `json:"more"`
					Truncated  bool         `json:"truncated,omitempty"`
					Partial    string       `json:"partial,omitempty"`
					NotCovered string       `json:"notCovered,omitempty"`
					Deaths     *deathTotals `json:"conflictDeaths,omitempty"`
					NoDeaths   string       `json:"deathTotals,omitempty"`
					Credits    []credit     `json:"credits,omitempty"`
				}{items, more || cut, cut, partial, notCovered, deaths, noDeaths, x.credits(ctx, srcIDs...)}
			})
			for i := range out[:shown] {
				t.cite(out[i].citable())
			}
			return res, nil
		},
	}
}

// deathTotals are the deaths behind a conflicts search, as the map's key
// gives them (ADR 46): two numbers that share no record. They are worded and
// rounded here, as the key does it; given the exact sums, the model quotes
// those.
type deathTotals struct {
	Placed    string          `json:"atMappedPlaces"`
	Unplaced  string          `json:"noExactPlace"`
	ByCountry []countryDeaths `json:"noExactPlaceByCountry,omitempty"` // most first
	Note      string          `json:"note"`
}

type countryDeaths struct {
	ISO2   string `json:"iso2"`
	Deaths string `json:"deaths"`
	Whose  string `json:"whose,omitempty"`
}

const (
	deathTotalsNote = "UCDP's best estimates for the past 90 days, not a full count. " +
		"atMappedPlaces covers every matching event, listed or not. noExactPlace is more deaths, known only by country, " +
		"and covers each whole country even when the search was a smaller area. " +
		"Give both, apart, with the figures as written. No death is in both, so they can be added if one number is asked for. " +
		"They say where people died. Where an entry has whose, always say it; otherwise never say who they were, " +
		"their nationality or their side. A side with no figure is not a side with no losses: UCDP may have no count of them, " +
		"so say that, and never compare the sides."
	deathTotalsFiltered = "None for this search: they exist only for conflicts alone, by country, bbox or neither, " +
		"with no near, time, severity, source or status. To say how many died, search that way; never add up the listed events."
	deathTotalsNotLoaded = "Not loaded yet: say that Shield cannot give a total now, and never add up the listed events."
)

// conflictDeaths are the death totals of a search for q, or why a search
// that includes conflicts has none: the model would else add up the events
// it was given, which misses most of the deaths. Both are empty for a
// search without conflicts. picked: the search also drops events by when
// they started, which the totals cannot follow.
func (x *data) conflictDeaths(ctx context.Context, q *domain.EventQuery, picked bool) (*deathTotals, string, error) {
	if !slices.Contains(q.Types, domain.TypeConflict) {
		return nil, "", nil
	}
	if picked || !events.IsConflictLayer(q) {
		return nil, deathTotalsFiltered, nil
	}
	d, ok, err := x.d.Events.ConflictDeaths(ctx, *q)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, deathTotalsNotLoaded, nil
	}
	out := &deathTotals{Placed: about(d.Placed), Note: deathTotalsNote}
	var unplaced int64
	for _, c := range d.Unplaced {
		unplaced += c.Deaths
		in := countryDeaths{ISO2: c.ISO2, Deaths: about(c.Deaths)}
		if c.Forces != "" {
			share := "mostly"
			if c.ForcesDeaths == c.Deaths {
				share = "all"
			}
			in.Whose = share + " documented losses of " + c.Forces + "'s forces"
		}
		out.ByCountry = append(out.ByCountry, in)
	}
	out.Unplaced = about(unplaced)
	return out, "", nil
}

// about words an added-up estimate as the map's key rounds it: 1150 is
// "about 1,200", 544 "about 540", 57 "about 57".
func about(n int64) string {
	step := int64(1)
	switch {
	case n == 0:
		return "none"
	case n >= 1000:
		step = 100
	case n >= 100:
		step = 10
	}
	s := strconv.FormatInt((n+step/2)/step*step, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "about " + s
}

// onlySource are the types a single source feeds. With it off, finding no
// events of the type says nothing about the world.
var onlySource = map[domain.EventType]string{
	domain.TypeVolcanicAsh: "vaac-washington",
	domain.TypeConflict:    "ucdp",
}

// notCovered tells the model which of the searched types have no source
// switched on, or whose only source has never loaded; empty when neither.
func (x *data) notCovered(ctx context.Context, types []domain.EventType) string {
	list, byID := x.sources(ctx)
	if len(list) == 0 {
		return ""
	}
	var off, unloaded []string
	for _, t := range types {
		id, ok := onlySource[t]
		switch {
		case !ok:
		case !byID[id].Enabled:
			off = append(off, string(t))
		case byID[id].LastSuccessAt == nil:
			unloaded = append(unloaded, string(t))
		}
	}
	var msgs []string
	if len(off) > 0 {
		msgs = append(msgs, "Shield has no source switched on for "+strings.Join(off, ", ")+
			". It cannot tell whether there is any: say that, and never answer no.")
	}
	if len(unloaded) > 0 {
		msgs = append(msgs, "Shield's source for "+strings.Join(unloaded, ", ")+
			" has not loaded yet. It cannot tell whether there is any: say that, and never answer no.")
	}
	return strings.Join(msgs, " ")
}

// notLoaded is a layer tool's warning when its source has never loaded:
// an empty answer then says nothing about the place.
func (x *data) notLoaded(ctx context.Context, id, layer string) string {
	_, byID := x.sources(ctx)
	if s, ok := byID[id]; !ok || s.LastSuccessAt != nil {
		return ""
	}
	return "Shield's " + layer + " have not loaded yet, so this answer may be empty or incomplete: say that, and never that there are none."
}

// search_events' orders besides the store's own.
const (
	sortNewest    = "newest"
	sortMagnitude = "magnitude"
	// scanEvents is the most the events parser reads at once.
	scanEvents = 2000
)

// pickEvents keeps the events that started at or after started, when set,
// and sorts them by order, when set; ties keep the store's order.
func pickEvents(recs []domain.EventRecord, started *time.Time, order string, now time.Time) []domain.EventRecord {
	out := make([]domain.EventRecord, 0, len(recs))
	for i := range recs {
		if started == nil || !startOf(&recs[i], now).Before(*started) {
			out = append(out, recs[i])
		}
	}
	switch order {
	case sortNewest:
		sort.SliceStable(out, func(i, j int) bool { return startOf(&out[i], now).After(startOf(&out[j], now)) })
	case sortMagnitude:
		sort.SliceStable(out, func(i, j int) bool { return magnitude(&out[i]) > magnitude(&out[j]) })
	}
	return out
}

// startOf is when the event began. One that is still to come counts from
// its source's last update: tomorrow's storm warning is not newer than the
// quake of a minute ago.
func startOf(r *domain.EventRecord, now time.Time) time.Time {
	at := r.ObservedAt
	if r.StartedAt != nil {
		at = *r.StartedAt
	}
	if at.After(now) && !r.UpdatedAt.IsZero() {
		return r.UpdatedAt
	}
	return at
}

// magnitude is an earthquake's, as USGS and EMSC give it (docs/attrs.md);
// anything without one sorts last.
func magnitude(r *domain.EventRecord) float64 {
	if m, ok := r.Attrs["mag"].(float64); ok {
		return m
	}
	return math.Inf(-1)
}

func setList(v url.Values, key string, vals []string) {
	if len(vals) > 0 {
		v.Set(key, strings.Join(vals, ","))
	}
}

func setStr(v url.Values, key string, s *string) {
	if s != nil && strings.TrimSpace(*s) != "" {
		v.Set(key, strings.TrimSpace(*s))
	}
}

// --- get_event ---

const maxAttrsBytes = 6 * 1024

func (x *data) getEvent() Tool {
	return Tool{
		Name: "get_event",
		Description: "Read one event in full: its source's own values (attrs, e.g. magnitude, wind, forecast track), " +
			"recent severity changes, and the source. Use the id from search_events or the user's selection. " +
			"related lists the same thing as other sources report it (for a volcano: its eruption, alert level and ash): " +
			"say it is also reported by them; they stay separate events, each with its own severity.",
		Kind:  KindData,
		Input: llm.Object(llm.Field("id", llm.String("The event id."))),
		Run: func(ctx context.Context, t *Turn, input json.RawMessage) (any, error) {
			if x.d.Events == nil {
				return nil, errUnavailable
			}
			var in struct {
				ID string `json:"id"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			id, err := uuid.Parse(strings.TrimSpace(in.ID))
			if err != nil {
				return nil, inputErr("id must be an event id from search_events")
			}
			d, err := x.d.Events.Detail(ctx, id)
			if errors.Is(err, domain.ErrNotFound) {
				return nil, inputErr("no event with that id (it may have been removed)")
			}
			if err != nil {
				return nil, err
			}
			e := fromRecord(&d.EventRecord)
			e.Summary = clip(d.Summary, 1200)
			attrs, omitted := trimAttrs(d.Attrs, maxAttrsBytes)
			type revision struct {
				At      time.Time      `json:"at"`
				Changes map[string]any `json:"changes"`
			}
			var revs []revision
			for i := len(d.Revisions) - 1; i >= 0 && len(revs) < 5; i-- {
				revs = append(revs, revision{At: d.Revisions[i].At, Changes: d.Revisions[i].Changes})
			}
			// Related events (ADR 41) are returned, so citable, but not
			// pointed at: the model points at them by opening or
			// highlighting them.
			type related struct {
				ID     string           `json:"id"`
				Source string           `json:"source"`
				Type   domain.EventType `json:"type"`
				Kind   domain.Kind      `json:"kind"`
				Status domain.Status    `json:"status"`
				Title  string           `json:"title"`
			}
			rel := make([]related, 0, len(d.Related))
			srcs := []string{d.SourceID}
			for i := range d.Related {
				r := &d.Related[i]
				rel = append(rel, related{r.ID, r.SourceID, r.Type, r.Kind, r.Status, clip(r.Title, 200)})
				t.cite(domain.AgentEvent{ID: r.ID, Type: r.Type, Title: clip(r.Title, 200)})
				if !slices.Contains(srcs, r.SourceID) {
					srcs = append(srcs, r.SourceID)
				}
			}
			t.cite(e.citable())
			t.point(e.ID)
			// The newest changes that fit: there is no narrower query to ask for.
			changes := func(items []revision) any {
				return struct {
					Event         event      `json:"event"`
					Attrs         any        `json:"attrs,omitempty"`
					AttrsOmitted  []string   `json:"attrsOmitted,omitempty"`
					RecentChanges []revision `json:"recentChanges,omitempty"`
					Related       []related  `json:"related,omitempty"`
					Credits       []credit   `json:"credits"`
				}{e, attrs, omitted, items, rel, x.credits(ctx, srcs...)}
			}
			for {
				out := changes(revs)
				if b, err := json.Marshal(out); err != nil || len(b) <= MaxResultBytes || len(revs) == 0 {
					return out, err
				}
				revs = revs[:len(revs)-1]
			}
		},
	}
}

// trimAttrs drops the largest attributes until the rest encode within
// limit, and names the ones it dropped. A forecast track usually fits; a
// long list of affected areas may not.
func trimAttrs(attrs map[string]any, limit int) (map[string]any, []string) {
	type sized struct {
		key  string
		size int
	}
	total, all := 2, make([]sized, 0, len(attrs))
	for k, v := range attrs {
		b, _ := json.Marshal(v)
		n := len(k) + len(b) + 4
		all = append(all, sized{k, n})
		total += n
	}
	if total <= limit {
		return attrs, nil
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].size > all[j].size || all[i].size == all[j].size && all[i].key < all[j].key
	})
	out := make(map[string]any, len(attrs))
	for k, v := range attrs {
		out[k] = v
	}
	var omitted []string
	for _, s := range all {
		if total <= limit {
			break
		}
		delete(out, s.key)
		omitted = append(omitted, s.key)
		total -= s.size
	}
	sort.Strings(omitted)
	return out, omitted
}

// --- countries ---

func (x *data) listCountries() Tool {
	return Tool{
		Name:        "list_countries",
		Description: "Countries with active events: how many, and the most severe level, busiest first.",
		Kind:        KindData,
		Input:       llm.Object(),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Countries == nil {
				return nil, errUnavailable
			}
			if err := decode(input, &struct{}{}); err != nil {
				return nil, err
			}
			list, err := x.d.Countries.List(ctx)
			if err != nil {
				return nil, err
			}
			type country struct {
				ISO2        string     `json:"iso2"`
				Name        string     `json:"name"`
				Active      int        `json:"activeEvents"`
				MaxSeverity string     `json:"maxSeverity"`
				BBox        [4]float64 `json:"bbox"`
			}
			var out []country
			for _, c := range list {
				if c.ActiveEvents > 0 {
					out = append(out, country{c.ISO2, c.Name, c.ActiveEvents, c.MaxSeverity, c.BBox})
				}
			}
			sort.SliceStable(out, func(i, j int) bool { return out[i].Active > out[j].Active })
			return fit(out, func(items []country, cut bool) any {
				return struct {
					Countries []country `json:"countries"`
					Truncated bool      `json:"truncated,omitempty"`
				}{items, cut}
			}), nil
		},
	}
}

func (x *data) countrySummary() Tool {
	return Tool{
		Name: "country_summary",
		Description: "One country: counts by severity, whether official warnings cover it, its most severe active events " +
			"and what changed in the last 24 hours. activeTotal and activeCounts are hazards only: armed conflicts and volcanic ash are not in them. " +
			"With changesAtLeast true there may be more changes than changesLast24h: say \"at least\".",
		Kind:  KindData,
		Input: llm.Object(llm.Field("iso2", llm.String("ISO 3166-1 alpha-2 code."))),
		Run: func(ctx context.Context, t *Turn, input json.RawMessage) (any, error) {
			if x.d.Countries == nil {
				return nil, errUnavailable
			}
			var in struct {
				ISO2 string `json:"iso2"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			iso2, err := params.Country(url.Values{"country": {in.ISO2}})
			if err != nil {
				return nil, err
			}
			if iso2 == "" {
				return nil, inputErr("iso2 is required")
			}
			s, err := x.d.Countries.Summary(ctx, iso2, x.d.Now().Add(-24*time.Hour))
			if errors.Is(err, domain.ErrNotFound) {
				return nil, inputErr("unknown country %s", iso2)
			}
			if err != nil {
				return nil, err
			}
			evs := make([]event, 0, len(s.Events))
			var srcIDs []string
			for i := range s.Events {
				evs = append(evs, fromRecord(&s.Events[i]))
				srcIDs = append(srcIDs, s.Events[i].SourceID)
			}
			type count struct {
				Type     string `json:"type"`
				Severity string `json:"severity"`
				Count    int    `json:"count"`
			}
			counts := make([]count, 0, len(s.Counts))
			total := 0
			for _, c := range s.Counts {
				total += c.Count
				counts = append(counts, count{string(c.Type), c.Severity, c.Count})
			}
			type coverage struct {
				OfficialWarnings bool     `json:"officialWarnings"`
				Sources          []string `json:"sources"`
			}
			cov := coverage{s.Coverage.OfficialWarnings, s.Coverage.Sources}
			shown := 0
			res := fit(evs, func(items []event, cut bool) any {
				shown = len(items)
				return struct {
					Country       string   `json:"country"`
					Name          string   `json:"name"`
					Total         int      `json:"activeTotal"`
					Counts        []count  `json:"activeCounts"`
					Coverage      coverage `json:"coverage"`
					Events        []event  `json:"events"`
					RecentChanges int      `json:"changesLast24h"`
					ChangesMore   bool     `json:"changesAtLeast,omitempty"`
					Truncated     bool     `json:"truncated,omitempty"`
					Credits       []credit `json:"credits,omitempty"`
				}{s.Country.ISO2, s.Country.Name, total, counts, cov, items, len(s.RecentChanges), len(s.RecentChanges) >= domain.MaxCountryChanges, cut, x.credits(ctx, srcIDs...)}
			})
			for i := range evs[:shown] {
				t.cite(evs[i].citable())
			}
			return res, nil
		},
	}
}

// --- what_changed ---

type changesInput struct {
	Since      *string  `json:"since"`
	Types      []string `json:"types"`
	Categories []string `json:"categories"`
	Severities []string `json:"severities"`
	Country    *string  `json:"country"`
	Limit      *int     `json:"limit"`
}

func (x *data) whatChanged() Tool {
	return Tool{
		Name: "what_changed",
		Description: "What changed recently: new, escalated, downgraded and ended events, counted and listed most severe first. " +
			"Default window 24 hours, at most 7 days. Conflicts and volcanic ash only when named.",
		Kind: KindData,
		Input: llm.Object(
			llm.Field("since", llm.Optional(llm.String("RFC 3339, within the last 7 days; default 24 hours ago."))),
			llm.Field("types", llm.Optional(llm.Array("Event types.", llm.String("", allTypes()...)))),
			llm.Field("categories", llm.Optional(llm.Array("Categories.", llm.String("", categoryNames()...)))),
			llm.Field("severities", llm.Optional(llm.Array("Severity now.", llm.String("", severityNames...)))),
			llm.Field("country", llm.Optional(llm.String("ISO 3166-1 alpha-2."))),
			llm.Field("limit", llm.Optional(llm.Integer("Changes listed, 1 to 50; default 30. Counts are never cut."))),
		),
		Run: func(ctx context.Context, t *Turn, input json.RawMessage) (any, error) {
			if x.d.Changes == nil {
				return nil, errUnavailable
			}
			var in changesInput
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			v := url.Values{}
			setStr(v, "since", in.Since)
			setList(v, "type", in.Types)
			setList(v, "category", in.Categories)
			setList(v, "severity", in.Severities)
			setStr(v, "country", in.Country)
			limit := defaultChanges
			if in.Limit != nil {
				if *in.Limit < 1 || *in.Limit > maxEvents {
					return nil, inputErr("limit must be from 1 to %d", maxEvents)
				}
				limit = *in.Limit
			}
			now := x.d.Now().UTC()
			q, _, err := changes.ParseQuery(v, now)
			if err != nil {
				return nil, err
			}
			rows, err := x.d.Changes.List(ctx, q)
			if err != nil {
				return nil, err
			}
			for {
				a := changes.Summarize(rows, q.Since, now, limit)
				srcIDs := make([]string, 0, len(a.Changes))
				for i := range a.Changes {
					srcIDs = append(srcIDs, a.Changes[i].Source)
				}
				out := struct {
					changes.Answer
					Credits []credit `json:"credits,omitempty"`
				}{a, x.credits(ctx, srcIDs...)}
				b, err := json.Marshal(out)
				if err != nil {
					return nil, err
				}
				if len(b) <= MaxResultBytes || limit <= 1 {
					for i := range a.Changes {
						c := &a.Changes[i]
						t.cite(domain.AgentEvent{ID: c.EventID, Type: domain.EventType(c.Type), Title: clip(c.Title, 200), StartedAt: c.StartedAt, UpdatedAt: c.At})
					}
					return out, nil
				}
				limit /= 2
			}
		},
	}
}

// --- heat_detections ---

func (x *data) heatDetections() Tool {
	return Tool{
		Name: "heat_detections",
		Description: "Satellite heat detections (NASA FIRMS, VIIRS) in an area: hot spots seen from orbit. " +
			"Always call them satellite heat detections, never fires: many are not fires. Default the last 24 hours, at most 48. " +
			"count and countByCountry cover every detection in the area and time: quote them, do not count the list, which holds only the strongest. " +
			"With atLeast true there were even more than count: say \"at least\".",
		Kind: KindData,
		Input: llm.Object(
			llm.Field("bbox", bboxSchema),
			llm.Field("hours", llm.Optional(llm.Integer("1 to 48; default 24."))),
		),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Fires == nil {
				return nil, errUnavailable
			}
			var in struct {
				BBox  []float64 `json:"bbox"`
				Hours *int      `json:"hours"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			bb, err := parseBBox(in.BBox)
			if err != nil {
				return nil, err
			}
			hours := 24
			if in.Hours != nil {
				if *in.Hours < 1 || *in.Hours > 48 {
					return nil, inputErr("hours must be from 1 to 48")
				}
				hours = *in.Hours
			}
			q := domain.FireQuery{BBox: bb, Since: x.d.Now().Add(-time.Duration(hours) * time.Hour)}
			pts, more, err := x.d.Fires.Points(ctx, q, countDetections)
			if err != nil {
				return nil, err
			}
			type detection struct {
				Lon        float64   `json:"lon"`
				Lat        float64   `json:"lat"`
				At         time.Time `json:"at"`
				FRP        *float32  `json:"frpMW,omitempty"`
				Confidence string    `json:"confidence,omitempty"`
				ISO2       string    `json:"country,omitempty"`
			}
			// The strongest first: fire radiative power, when known.
			sort.SliceStable(pts, func(i, j int) bool { return frp(pts[i].FRP) > frp(pts[j].FRP) })
			out := make([]detection, 0, min(len(pts), maxDetections))
			byCountry := map[string]int{}
			for _, p := range pts {
				if p.ISO2 != "" {
					byCountry[p.ISO2]++
				}
				if len(out) < maxDetections {
					out = append(out, detection{p.Lon, p.Lat, p.AcquiredAt, p.FRP, p.Confidence, p.ISO2})
				}
			}
			notLoaded := x.notLoaded(ctx, "firms", "satellite heat detections")
			return fit(out, func(items []detection, cut bool) any {
				return struct {
					Count      int            `json:"count"`
					ByCountry  map[string]int `json:"countByCountry,omitempty"`
					AtLeast    bool           `json:"atLeast,omitempty"`
					Detections []detection    `json:"detections"`
					Truncated  bool           `json:"truncated,omitempty"`
					NotLoaded  string         `json:"notLoaded,omitempty"`
					Credits    []credit       `json:"credits,omitempty"`
				}{len(pts), byCountry, more, items, cut || len(items) < len(pts), notLoaded, x.credits(ctx, "firms")}
			}), nil
		},
	}
}

func frp(f *float32) float32 {
	if f == nil {
		return -1
	}
	return *f
}

func parseBBox(b []float64) (*domain.BBox, error) {
	s, err := bboxValue(b)
	if err != nil {
		return nil, err
	}
	return params.BBox(url.Values{"bbox": {s}})
}

// --- aircraft_in_view ---

func (x *data) aircraftInView() Tool {
	return Tool{
		Name: "aircraft_in_view",
		Description: "Live aircraft positions (ADS-B, adsb.lol) in a small area, for questions about flights near a place or hazard. " +
			"Only boxes of a few degrees: a larger one is refused. Positions are minutes old; never a flight's route or history. " +
			"Give callsigns as they are: do not name an airline or nationality from one.",
		Kind:     KindData,
		External: true, // adsb.lol's quota is shared with the map
		Input:    llm.Object(llm.Field("bbox", bboxSchema)),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Aircraft == nil {
				return nil, errUnavailable
			}
			var in struct {
				BBox []float64 `json:"bbox"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			bb, err := parseBBox(in.BBox)
			if err != nil {
				return nil, err
			}
			res, err := x.d.Aircraft.InBox(ctx, *bb)
			if errors.Is(err, aircraft.ErrTooLarge) {
				return nil, inputErr("the area is too large for live flights; use a box of a few degrees")
			}
			if err != nil {
				return nil, err
			}
			type plane struct {
				Hex       string   `json:"hex"`
				Callsign  string   `json:"callsign,omitempty"`
				Type      string   `json:"type,omitempty"`
				Lon       float64  `json:"lon"`
				Lat       float64  `json:"lat"`
				AltFt     *int     `json:"altitudeFt,omitempty"`
				OnGround  bool     `json:"onGround,omitempty"`
				SpeedKt   *float64 `json:"groundSpeedKt,omitempty"`
				Emergency string   `json:"emergency,omitempty"`
				Military  bool     `json:"military,omitempty"`
			}
			out := make([]plane, 0, min(len(res.Aircraft), maxAircraft))
			for i := range res.Aircraft {
				if len(out) == maxAircraft {
					break
				}
				a := &res.Aircraft[i]
				out = append(out, plane{a.Hex, a.Callsign, a.TypeCode, a.Lon, a.Lat, a.AltitudeFt, a.OnGround, a.GroundSpeedKt, a.Emergency, a.Military})
			}
			return fit(out, func(items []plane, cut bool) any {
				return struct {
					Count       int       `json:"count"`
					Aircraft    []plane   `json:"aircraft"`
					DataAt      time.Time `json:"dataAt"`
					Complete    bool      `json:"complete"`
					Truncated   bool      `json:"truncated,omitempty"`
					Attribution string    `json:"attribution"`
				}{len(res.Aircraft), items, res.DataAt, res.Complete, cut || len(res.Aircraft) > len(items), adsblol.Attribution}
			}), nil
		},
	}
}

// --- military_bases, historic_sites ---

type place struct {
	ID          string  `json:"wikidata"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	Class       string  `json:"class,omitempty"`
	Description string  `json:"description,omitempty"`
	Operator    string  `json:"operator,omitempty"`
	Lon         float64 `json:"lon"`
	Lat         float64 `json:"lat"`
	Country     string  `json:"country,omitempty"`
	Heritage    bool    `json:"worldHeritage,omitempty"`
	DistanceKm  *int    `json:"distanceKm,omitempty"`
}

// area is where a layer tool looks: a bbox, or a circle around near. A
// circle gives each place its distance, so the model never estimates one
// (it put a site 80 km away at 59 in the live eval).
type area struct {
	bbox   *domain.BBox
	near   *[2]float64 // lon, lat
	radius float64     // km
}

const (
	defaultPlaceRadiusKm = 50
	maxPlaceRadiusKm     = 500
	earthRadiusKm        = 6371.0
)

var (
	nearSchema       = llm.Optional(llm.Array("A point [lon, lat]: places within radiusKm, nearest first, each with its distance. Use instead of bbox.", llm.Number("")))
	placeRadiusField = llm.Field("radiusKm", llm.Optional(llm.Number("Radius for near, 1 to 500 km; default 50.")))
)

func parseArea(bbox, near []float64, radiusKm *float64) (area, error) {
	switch {
	case near == nil && radiusKm != nil:
		return area{}, inputErr("radiusKm needs near")
	case near == nil && bbox == nil:
		return area{}, inputErr("give bbox or near")
	case near == nil:
		bb, err := parseBBox(bbox)
		return area{bbox: bb}, err
	case bbox != nil:
		return area{}, inputErr("give bbox or near, not both")
	case len(near) != 2 || near[0] < -180 || near[0] > 180 || near[1] < -90 || near[1] > 90:
		return area{}, inputErr("near must be [lon, lat]")
	}
	r := float64(defaultPlaceRadiusKm)
	if radiusKm != nil {
		r = *radiusKm
	}
	if r < 1 || r > maxPlaceRadiusKm || math.IsNaN(r) {
		return area{}, inputErr("radiusKm must be from 1 to %d", maxPlaceRadiusKm)
	}
	lon, lat := near[0], near[1]
	dLat := r / (earthRadiusKm * math.Pi / 180)
	bb := domain.BBox{MinLat: math.Max(-90, lat-dLat), MaxLat: math.Min(90, lat+dLat), MinLon: -180, MaxLon: 180}
	if c := math.Cos((math.Abs(lat) + dLat) * math.Pi / 180); math.Abs(lat)+dLat < 90 && c > 0 {
		dLon := dLat / c
		if dLon < 180 {
			// west > east crosses the antimeridian, as the store expects.
			bb.MinLon, bb.MaxLon = math.Remainder(lon-dLon, 360), math.Remainder(lon+dLon, 360)
		}
	}
	return area{bbox: &bb, near: &[2]float64{lon, lat}, radius: r}, nil
}

// keep reports whether a place at lon, lat is in the area, and sets its
// distance when the area is a circle.
func (a area) keep(p *place) bool {
	if a.near == nil {
		return true
	}
	d := greatCircleKm(a.near[0], a.near[1], p.Lon, p.Lat)
	if d > a.radius {
		return false
	}
	km := int(math.Round(d))
	p.DistanceKm = &km
	return true
}

// sort puts the nearest first when the area is a circle.
func (a area) sort(places []place) {
	if a.near != nil {
		sort.SliceStable(places, func(i, j int) bool { return *places[i].DistanceKm < *places[j].DistanceKm })
	}
}

func greatCircleKm(lon1, lat1, lon2, lat2 float64) float64 {
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusKm * math.Asin(math.Min(1, math.Sqrt(h)))
}

func (x *data) militaryBases() Tool {
	return Tool{
		Name: "military_bases",
		Description: "Military installations listed on Wikidata in an area (listed, not necessarily active). " +
			"For how far one is from a place, use near: never work out a distance yourself.",
		Kind:  KindData,
		Input: llm.Object(llm.Field("bbox", llm.Optional(bboxSchema)), llm.Field("near", nearSchema), placeRadiusField),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Bases == nil {
				return nil, errUnavailable
			}
			var in struct {
				BBox     []float64 `json:"bbox"`
				Near     []float64 `json:"near"`
				RadiusKm *float64  `json:"radiusKm"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			ar, err := parseArea(in.BBox, in.Near, in.RadiusKm)
			if err != nil {
				return nil, err
			}
			rows, err := x.d.Bases.InBox(ctx, ar.bbox)
			if err != nil {
				return nil, err
			}
			out := make([]place, 0, min(len(rows), maxPlaces))
			for i := range rows {
				if len(out) == maxPlaces {
					break
				}
				b := &rows[i]
				p := place{ID: b.QID, Name: b.Name, Kind: string(b.Kind), Class: b.Class, Description: clip(b.Description, 120), Operator: b.Operator, Lon: b.Lon, Lat: b.Lat, Country: b.ISO2}
				if ar.keep(&p) {
					out = append(out, p)
				}
			}
			ar.sort(out)
			total := len(out)
			if len(rows) > maxPlaces {
				total = len(rows) // at least this many in the box; the circle is smaller
			}
			return placesResult(out, total, "Wikidata (CC0)", x.notLoaded(ctx, "wikidata-bases", "military bases")), nil
		},
	}
}

func (x *data) historicSites() Tool {
	return Tool{
		Name: "historic_sites",
		Description: "Historic sites listed on Wikidata in an area: military heritage, castles, memorials and landmarks, most notable first. " +
			"For sites within a distance of a place, use near: results come nearest first with their distance. Never work out a distance yourself.",
		Kind: KindData,
		Input: llm.Object(
			llm.Field("bbox", llm.Optional(bboxSchema)),
			llm.Field("near", nearSchema),
			placeRadiusField,
			llm.Field("kinds", llm.Optional(llm.Array("Kinds to include.", llm.String("", "military", "castle", "memorial", "general")))),
			llm.Field("worldHeritage", llm.Optional(llm.Boolean("Only UNESCO World Heritage Sites."))),
		),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Historic == nil {
				return nil, errUnavailable
			}
			var in struct {
				BBox          []float64 `json:"bbox"`
				Near          []float64 `json:"near"`
				RadiusKm      *float64  `json:"radiusKm"`
				Kinds         []string  `json:"kinds"`
				WorldHeritage *bool     `json:"worldHeritage"`
			}
			if err := decode(input, &in); err != nil {
				return nil, err
			}
			ar, err := parseArea(in.BBox, in.Near, in.RadiusKm)
			if err != nil {
				return nil, err
			}
			q := domain.HistoricQuery{BBox: ar.bbox, WorldHeritage: in.WorldHeritage != nil && *in.WorldHeritage}
			for _, k := range in.Kinds {
				hk, ok := domain.ParseHistoricKind(k)
				if !ok {
					return nil, inputErr("unknown kind %q", k)
				}
				q.Kinds = append(q.Kinds, hk)
			}
			rows, more, err := x.d.Historic.Points(ctx, q, maxPlaces)
			if err != nil {
				return nil, err
			}
			out := make([]place, 0, len(rows))
			for i := range rows {
				h := &rows[i]
				p := place{ID: h.QID, Name: h.Name, Kind: string(h.Kind), Class: h.Class, Description: clip(h.Description, 120), Lon: h.Lon, Lat: h.Lat, Country: h.ISO2, Heritage: h.WorldHeritage}
				if ar.keep(&p) {
					out = append(out, p)
				}
			}
			ar.sort(out)
			n := len(out)
			if more {
				n++ // "at least"
			}
			return placesResult(out, n, "Wikidata (CC0)", x.notLoaded(ctx, "wikidata-historic", "historic sites")), nil
		},
	}
}

func placesResult(items []place, total int, attribution, notLoaded string) any {
	return fit(items, func(items []place, cut bool) any {
		return struct {
			Places      []place `json:"places"`
			More        bool    `json:"more"`
			Truncated   bool    `json:"truncated,omitempty"`
			NotLoaded   string  `json:"notLoaded,omitempty"`
			Attribution string  `json:"attribution"`
		}{items, total > len(items), cut, notLoaded, attribution}
	})
}

// --- data_sources ---

func (x *data) dataSources() Tool {
	return Tool{
		Name: "data_sources",
		Description: "Shield's data sources: what each covers, whether it issues official warnings, how often it updates, " +
			"when it was last read successfully, and its license and required credit.",
		Kind:  KindData,
		Input: llm.Object(),
		Run: func(ctx context.Context, _ *Turn, input json.RawMessage) (any, error) {
			if x.d.Sources == nil {
				return nil, errUnavailable
			}
			if err := decode(input, &struct{}{}); err != nil {
				return nil, err
			}
			list, _ := x.sources(ctx)
			if list == nil {
				return nil, errUnavailable
			}
			type src struct {
				ID          string     `json:"id"`
				Name        string     `json:"name"`
				Coverage    []string   `json:"coverage,omitempty"`
				Official    bool       `json:"officialWarnings,omitempty"`
				Cadence     string     `json:"cadence,omitempty"`
				LastSuccess *time.Time `json:"lastSuccessAt,omitempty"`
				LastAgo     string     `json:"lastSuccessAgo,omitempty"`
				Failing     bool       `json:"failing,omitempty"`
				License     string     `json:"license,omitempty"`
				Attribution string     `json:"attribution,omitempty"`
			}
			out := make([]src, 0, len(list))
			for i := range list {
				s := &list[i]
				if !s.Enabled {
					continue
				}
				failing := s.LastErrorAt != nil && (s.LastSuccessAt == nil || s.LastErrorAt.After(*s.LastSuccessAt))
				ago := ""
				if s.LastSuccessAt != nil {
					ago = strings.TrimSuffix(x.d.Now().Sub(*s.LastSuccessAt).Truncate(time.Minute).String(), "0s")
				}
				out = append(out, src{s.ID, s.Name, s.Coverage, s.OfficialWarnings, s.Cadence, s.LastSuccessAt, ago, failing, s.License, s.Attribution})
			}
			return fit(out, func(items []src, cut bool) any {
				return struct {
					Sources   []src `json:"sources"`
					Truncated bool  `json:"truncated,omitempty"`
				}{items, cut}
			}), nil
		},
	}
}
