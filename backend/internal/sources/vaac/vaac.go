// Package vaac ingests the volcanic ash advisories of the Washington
// Volcanic Ash Advisory Center (NOAA/NESDIS), ADR 38.
//
// Feed: the advisories page lists each advisory of the past weeks as an
// IWXXM 3.0 XML file (ICAO's Volcanic Ash Advisory), one file per issue,
// named FVXXnn_YYYYMMDD_HHMM. There is no other index (the directory
// answers 403). Every PollInterval the page is read, and each file issued
// within Horizon and not yet seen is fetched once and kept by name.
//
// One event per volcano, keyed by its Smithsonian (GVP) volcano number,
// which every advisory gives with the name ("SANTA MARIA 342030"); the
// FVXX header is a reused slot, not an identity. Its state is a function of
// the volcano's latest advisory and the clock:
//   - active, with the observed ash clouds as its geometry (the volcano
//     when none is drawable), until the advisory's next-advisory time plus
//     Grace passes: then ended at next-advisory time plus Grace (an
//     advisory with ash but no next time stands for Grace from its issue);
//   - ended at its issue time when the advisory is final: no next advisory
//     and no identifiable ash (24 of the 350 readable advisories,
//     2026-11-15 to 12-02).
//
// A stored active volcano with no advisory within Horizon ends at its last
// observation, after a non-empty read of the page and only while every
// file within Horizon has been read: an unreadable file (an HTTP error or
// a body that does not parse) is skipped, retried after RetryUnreadable,
// and holds those endings back. A correction keeps the
// advisory number; the later issue wins. Only OPERATIONAL advisories count.
//
// Ash is aviation information, not a hazard on the ground: type
// volcanic_ash, its own category, out of hazard counts and defaults like
// conflicts (ADR 27). VAACs grade nothing, so severity is one provisional
// level; the flight levels are kept verbatim.
//
// License: public domain (NOAA, a US government work).
package vaac

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"shield/internal/domain"
	"shield/internal/fetch"
	"shield/internal/ingest"
	"shield/internal/metrics"
	"shield/internal/severity"
)

const (
	// ID is the source key.
	ID = "vaac-washington"
	// ListURL is the page listing the advisories.
	ListURL = "https://www.ospo.noaa.gov/products/atmosphere/vaac/messages.html"
	// FileBase is what the page's file links are relative to.
	FileBase = "https://www.ospo.noaa.gov"
	// PageURL is a volcano's own page, by its name without spaces.
	PageURL = "https://www.ospo.noaa.gov/products/atmosphere/vaac/volcanoes/%s.html"
	// PollInterval: advisories are issued about every 6 hours per volcano,
	// sooner on a new eruption; the page is cached for 5 minutes.
	PollInterval = 10 * time.Minute
	// Horizon is how far back advisories are read.
	Horizon = 48 * time.Hour
	// Grace is how long past its next-advisory time an advisory still
	// stands. Each next advisory came at or before its stated time, or
	// at most 0.1 h after, across the advisories seen from 2026-11-15
	// to 12-02; a whole missed cycle ends the event.
	Grace = 6 * time.Hour
	// RetryUnreadable is how long an unreadable file waits before it is
	// fetched again.
	RetryUnreadable = time.Hour
)

// Store is what the adapter needs.
type Store interface {
	ingest.EventStore
	ActiveStarts(ctx context.Context, sourceID string) (map[string]time.Time, error)
	ActiveObserved(ctx context.Context, sourceID string) (map[string]time.Time, error)
	ResolveEach(ctx context.Context, sourceID string, ends map[string]time.Time) (int, error)
}

// Source is the adapter.
type Source struct {
	listURL  string
	fileBase string
	client   *fetch.Client
	store    Store
	logger   *slog.Logger
	now      func() time.Time

	mu     sync.Mutex
	files  map[string]Advisory  // by file name, within Horizon
	failed map[string]time.Time // unreadable files by name: when last tried
}

// New builds the adapter on the production page.
func New(client *fetch.Client, store Store, logger *slog.Logger) *Source {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Source{
		listURL: ListURL, fileBase: FileBase, client: client, store: store, logger: logger,
		now: time.Now, files: map[string]Advisory{}, failed: map[string]time.Time{},
	}
}

// Info implements ingest.Source.
func (*Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		ID:          ID,
		Name:        "Washington Volcanic Ash Advisory Center (NOAA)",
		URL:         "https://www.ospo.noaa.gov/products/atmosphere/vaac/",
		License:     "Public domain (U.S. Government work)",
		Attribution: "NOAA/NESDIS Washington Volcanic Ash Advisory Center",
		// No NOAA or NESDIS page states terms for these advisories
		// (sources-licensing.md), so none is linked.
		Scope:        "Volcanic ash clouds for aviation from the Washington VAAC (Mexico, Central and South America, Hawaii), with 6 to 18 hour forecasts",
		Cadence:      "about every 6 hours per erupting volcano",
		PollInterval: PollInterval,
		// On by the owner's call (2026-12-12), not on NOAA's written word: the
		// terms are still Shield's reading (ADR 38, sources-licensing.md).
		Enabled:   true,
		NonHazard: true,
	}
}

var fileLink = regexp.MustCompile(`href="(/products/atmosphere/vaac/volcanoes/xml_files/(FVXX\d\d_(\d{8}_\d{4}))\.xml)"`)

// Listed is one advisory file the page links.
type Listed struct {
	Path, Name string
	Issued     time.Time // from the name
}

// ParseList reads the page's links to advisory files, once each.
func ParseList(page []byte) []Listed {
	seen := map[string]bool{}
	var out []Listed
	for _, m := range fileLink.FindAllSubmatch(page, -1) {
		name := string(m[2])
		if seen[name] {
			continue
		}
		at, err := time.Parse("20060102_1504", string(m[3]))
		if err != nil {
			continue
		}
		seen[name] = true
		out = append(out, Listed{Path: string(m[1]), Name: name, Issued: at})
	}
	return out
}

// Poll implements ingest.Source.
func (s *Source) Poll(ctx context.Context, _ domain.Validators) (ingest.Result, error) {
	page, err := s.client.Get(ctx, s.listURL, domain.Validators{})
	if err != nil {
		return ingest.Result{}, err
	}
	now := s.now()
	listed := ParseList(page.Body)
	if len(listed) == 0 {
		return ingest.Result{}, errors.New("vaac: the advisories page links no advisories")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	inHorizon := map[string]bool{}
	unreadable := 0 // files within Horizon not read, this poll or still waiting to retry
	for _, l := range listed {
		if now.Sub(l.Issued) > Horizon {
			continue
		}
		inHorizon[l.Name] = true
		if _, ok := s.files[l.Name]; ok {
			continue
		}
		if at, ok := s.failed[l.Name]; ok && now.Sub(at) < RetryUnreadable {
			unreadable++
			continue
		}
		a, err := s.read(ctx, l)
		if err != nil {
			if ctx.Err() != nil || !unreadableErr(err) {
				return ingest.Result{}, err
			}
			unreadable++
			s.failed[l.Name] = now
			metrics.SourceSkipped.WithLabelValues(ID, "unreadable").Inc()
			s.logger.Warn("vaac advisory unreadable", "file", l.Name, "err", err)
			continue
		}
		delete(s.failed, l.Name)
		s.files[l.Name] = a
	}
	for name := range s.files {
		if !inHorizon[name] {
			delete(s.files, name)
		}
	}
	for name := range s.failed {
		if !inHorizon[name] {
			delete(s.failed, name)
		}
	}
	advisories := slices.Collect(maps.Values(s.files))
	starts, err := s.store.ActiveStarts(ctx, ID)
	if err != nil {
		return ingest.Result{}, err
	}
	n, err := s.store.Upsert(ctx, ID, Events(advisories, starts, now))
	if err != nil {
		return ingest.Result{}, err
	}
	if unreadable > 0 {
		// The unread file could be a volcano's only advisory: end nothing
		// for silence until every file within Horizon has been read.
		return ingest.Result{Upserted: n}, nil
	}
	r, err := s.resolveUnheard(ctx, advisories)
	if err != nil {
		return ingest.Result{}, err
	}
	return ingest.Result{Upserted: n + r}, nil
}

// read fetches and parses one listed advisory.
func (s *Source) read(ctx context.Context, l Listed) (Advisory, error) {
	resp, err := s.client.Get(ctx, s.fileBase+l.Path, domain.Validators{})
	if err != nil {
		return Advisory{}, err
	}
	a, err := ParseAdvisory(resp.Body)
	if err != nil {
		return Advisory{}, err
	}
	a.FileName = l.Name
	return a, nil
}

// unreadableErr reports whether err is about one file (gone: 404 or 410,
// or a body that does not parse): such a file is skipped and retried
// later. Anything else (a refusal, a rate limit, a server error, the
// network) fails the poll, so the source shows unhealthy and backs off
// rather than parking every file and reporting success.
func unreadableErr(err error) bool {
	var status *fetch.StatusError
	if errors.As(err, &status) {
		return status.Status == http.StatusNotFound || status.Status == http.StatusGone
	}
	return errors.Is(err, errAdvisory)
}

// resolveUnheard ends, at its last observation, a stored active volcano
// with no advisory within Horizon.
func (s *Source) resolveUnheard(ctx context.Context, advisories []Advisory) (int, error) {
	heard := make(map[string]bool, len(advisories))
	for i := range advisories {
		heard[advisories[i].Number] = true
	}
	observed, err := s.store.ActiveObserved(ctx, ID)
	if err != nil {
		return 0, err
	}
	ends := map[string]time.Time{}
	for id, at := range observed {
		if !heard[id] {
			ends[id] = at
		}
	}
	return s.store.ResolveEach(ctx, ID, ends)
}

// Advisory is what Shield reads from one advisory.
type Advisory struct {
	Volcano      string // name as written, without the number
	Number       string // GVP volcano number
	Region       string
	Lat, Lon     float64
	SummitFt     int
	AdvisoryNo   string
	Issued       time.Time
	Correction   bool
	Source       string // informationSource
	Details      string // eruptionDetails
	Remarks      string
	ObservedAt   time.Time // the observation's time; Issued when absent
	Clouds       []Cloud   // observed or estimated; none when not identifiable
	Forecasts    []Forecast
	NextAdvisory *time.Time
	Identifiable bool
	MotionDeg    *float64
	MotionKnots  *float64
	FileName     string
}

// Final reports whether the advisory closes the series: no next advisory
// and no identifiable ash.
func (a *Advisory) Final() bool { return a.NextAdvisory == nil && !a.Identifiable }

// Cloud is one ash cloud: its outline (lon, lat, closed) and flight levels.
type Cloud struct {
	Ring       [][2]float64
	BaseFL     int // 0 for the ground
	TopFL      int
	BaseGround bool
}

// Forecast is the ash expected at a time; no clouds when none is expected.
type Forecast struct {
	At     time.Time
	Clouds []Cloud
	Status string
}

type xmlTime struct {
	Pos string `xml:"TimeInstant>timePosition"`
}

type xmlCloud struct {
	Upper   xmlLimit `xml:"ashCloudExtent>AirspaceVolume>upperLimit"`
	Lower   xmlLimit `xml:"ashCloudExtent>AirspaceVolume>lowerLimit"`
	PosList []string `xml:"ashCloudExtent>AirspaceVolume>horizontalProjection>Surface>patches>PolygonPatch>exterior>LinearRing>posList"`
	Dir     string   `xml:"directionOfMotion"`
	Speed   string   `xml:"speedOfMotion"`
}

type xmlLimit struct {
	UOM   string `xml:"uom,attr"`
	Value string `xml:",chardata"`
}

type xmlAdvisory struct {
	Usage      string  `xml:"permissibleUsage,attr"`
	Status     string  `xml:"reportStatus,attr"`
	Issue      xmlTime `xml:"issueTime"`
	Name       string  `xml:"volcano>EruptingVolcano>name"`
	Pos        string  `xml:"volcano>EruptingVolcano>position>Point>pos"`
	Region     string  `xml:"stateOrRegion"`
	Summit     string  `xml:"summitElevation"`
	AdvisoryNo string  `xml:"advisoryNumber"`
	Info       string  `xml:"informationSource"`
	Details    string  `xml:"eruptionDetails"`
	Obs        struct {
		Status string     `xml:"status,attr"`
		Time   xmlTime    `xml:"phenomenonTime"`
		Clouds []xmlCloud `xml:"ashCloud>VolcanicAshCloudObservedOrEstimated"`
	} `xml:"observation>VolcanicAshObservedOrEstimatedConditions"`
	Forecasts []xmlForecast `xml:"forecast>VolcanicAshForecastConditions"`
	Remarks   string        `xml:"remarks"`
	Next      *xmlTime      `xml:"nextAdvisoryTime"`
}

type xmlForecast struct {
	Status string     `xml:"status,attr"`
	Time   xmlTime    `xml:"phenomenonTime"`
	Clouds []xmlCloud `xml:"ashCloud>VolcanicAshCloudForecast"`
}

type xmlBulletin struct {
	Advisories []xmlAdvisory `xml:"meteorologicalInformation>VolcanicAshAdvisory"`
}

var nameNumber = regexp.MustCompile(`^(.*\S)\s+(\d{6})$`)

// errAdvisory marks an advisory that cannot be read.
var errAdvisory = errors.New("vaac: unreadable advisory")

// ParseAdvisory reads one IWXXM bulletin holding one advisory.
func ParseAdvisory(body []byte) (Advisory, error) {
	a, err := parseAdvisory(body)
	if err != nil {
		return Advisory{}, fmt.Errorf("%w: %w", errAdvisory, err)
	}
	return a, nil
}

func parseAdvisory(body []byte) (Advisory, error) {
	var b xmlBulletin
	if err := xml.Unmarshal(body, &b); err != nil {
		return Advisory{}, fmt.Errorf("vaac: decode: %w", err)
	}
	if len(b.Advisories) != 1 {
		return Advisory{}, fmt.Errorf("vaac: %d advisories in the bulletin", len(b.Advisories))
	}
	x := &b.Advisories[0]
	if x.Usage != "OPERATIONAL" {
		return Advisory{}, fmt.Errorf("vaac: permissibleUsage %q", x.Usage)
	}
	m := nameNumber.FindStringSubmatch(strings.TrimSpace(x.Name))
	if m == nil {
		return Advisory{}, fmt.Errorf("vaac: volcano %q has no number", x.Name)
	}
	issued, err := time.Parse(time.RFC3339, strings.TrimSpace(x.Issue.Pos))
	if err != nil {
		return Advisory{}, fmt.Errorf("vaac: issue time: %w", err)
	}
	lat, lon, err := latLon(x.Pos)
	if err != nil {
		return Advisory{}, fmt.Errorf("vaac: volcano position: %w", err)
	}
	a := Advisory{
		Volcano: m[1], Number: m[2], Region: strings.TrimSpace(x.Region), Lat: lat, Lon: lon,
		AdvisoryNo: strings.TrimSpace(x.AdvisoryNo), Issued: issued, Correction: x.Status == "CORRECTION",
		Source: strings.TrimSpace(x.Info), Details: strings.TrimSpace(x.Details), Remarks: strings.TrimSpace(x.Remarks),
		ObservedAt: issued, Identifiable: x.Obs.Status == "IDENTIFIABLE",
	}
	if ft, err := strconv.Atoi(strings.TrimSpace(x.Summit)); err == nil {
		a.SummitFt = ft
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(x.Obs.Time.Pos)); err == nil {
		a.ObservedAt = t
	}
	if a.Identifiable {
		for i := range x.Obs.Clouds {
			c, err := cloud(&x.Obs.Clouds[i])
			if errors.Is(err, errSkipCloud) {
				continue // a line at the summit, or across the antimeridian
			}
			if err != nil {
				return Advisory{}, err
			}
			a.Clouds = append(a.Clouds, c)
			if a.MotionDeg == nil {
				a.MotionDeg, a.MotionKnots = number(x.Obs.Clouds[i].Dir), number(x.Obs.Clouds[i].Speed)
			}
		}
	}
	for i := range x.Forecasts {
		// A forecast that cannot be read (or an empty element: that time
		// is not given) is left out; the observation still stands.
		if fc, err := forecast(&x.Forecasts[i]); err == nil {
			a.Forecasts = append(a.Forecasts, fc)
		}
	}
	if x.Next != nil {
		if pos := strings.TrimSpace(x.Next.Pos); pos != "" {
			t, err := time.Parse(time.RFC3339, pos)
			if err != nil {
				return Advisory{}, fmt.Errorf("vaac: next advisory time: %w", err)
			}
			a.NextAdvisory = &t
		}
	}
	return a, nil
}

func forecast(f *xmlForecast) (Forecast, error) {
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(f.Time.Pos))
	if err != nil {
		return Forecast{}, fmt.Errorf("vaac: forecast time: %w", err)
	}
	fc := Forecast{At: at, Status: f.Status}
	if f.Status != "PROVIDED" {
		return fc, nil
	}
	for j := range f.Clouds {
		c, err := cloud(&f.Clouds[j])
		if errors.Is(err, errSkipCloud) {
			continue
		}
		if err != nil {
			return Forecast{}, err
		}
		fc.Clouds = append(fc.Clouds, c)
	}
	return fc, nil
}

func number(s string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return &v
}

// latLon reads a "lat lon" position, as IWXXM writes it.
func latLon(s string) (lat, lon float64, err error) {
	f := strings.Fields(s)
	if len(f) != 2 {
		return 0, 0, fmt.Errorf("position %q", s)
	}
	if lat, err = strconv.ParseFloat(f[0], 64); err != nil {
		return 0, 0, err
	}
	if lon, err = strconv.ParseFloat(f[1], 64); err != nil {
		return 0, 0, err
	}
	if math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return 0, 0, fmt.Errorf("position %q out of range", s)
	}
	return lat, lon, nil
}

func cloud(x *xmlCloud) (Cloud, error) {
	if len(x.PosList) != 1 {
		return Cloud{}, fmt.Errorf("vaac: cloud with %d outlines", len(x.PosList))
	}
	f := strings.Fields(x.PosList[0])
	if len(f) < 6 || len(f)%2 != 0 {
		return Cloud{}, fmt.Errorf("vaac: cloud outline of %d numbers", len(f))
	}
	var c Cloud
	for i := 0; i < len(f); i += 2 {
		lat, lon, err := latLon(f[i] + " " + f[i+1])
		if err != nil {
			return Cloud{}, fmt.Errorf("vaac: cloud outline: %w", err)
		}
		c.Ring = append(c.Ring, [2]float64{lon, lat})
	}
	if c.Ring[0] != c.Ring[len(c.Ring)-1] {
		c.Ring = append(c.Ring, c.Ring[0])
	}
	if distinct(c.Ring) < 3 {
		return Cloud{}, fmt.Errorf("%w: fewer than three distinct points", errSkipCloud)
	}
	if lonSpan(c.Ring) > 180 {
		// Across the antimeridian: drawn flat it would circle the globe.
		// None seen: the advisories read reach no further west than Hawaii.
		return Cloud{}, fmt.Errorf("%w: across the antimeridian", errSkipCloud)
	}
	top, err := flightLevel(x.Upper)
	if err != nil {
		return Cloud{}, err
	}
	c.TopFL = top
	switch v := strings.ToUpper(strings.TrimSpace(x.Lower.Value)); v {
	case "GND", "SFC":
		c.BaseGround = true
	default:
		if c.BaseFL, err = flightLevel(x.Lower); err != nil {
			return Cloud{}, err
		}
	}
	return c, nil
}

// errSkipCloud is a cloud outline Shield cannot draw: one with fewer than
// three distinct points (a line at the summit), or one across the
// antimeridian. The cloud is left out, not the advisory.
var errSkipCloud = errors.New("vaac: cloud outline skipped")

func lonSpan(ring [][2]float64) float64 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range ring {
		lo, hi = math.Min(lo, p[0]), math.Max(hi, p[0])
	}
	return hi - lo
}

func distinct(ring [][2]float64) int {
	seen := map[[2]float64]bool{}
	for _, p := range ring {
		seen[p] = true
	}
	return len(seen)
}

func flightLevel(l xmlLimit) (int, error) {
	if l.UOM != "FL" {
		return 0, fmt.Errorf("vaac: limit %q in %q", l.Value, l.UOM)
	}
	return strconv.Atoi(strings.TrimSpace(l.Value))
}

// Events builds one event per volcano from its latest advisory. starts are
// the stored starts of active events. A series starts at its first
// advisory after the volcano's last final one; with no final in view, at
// the stored start when that is earlier. An ended volcano is sent only
// while it is stored active (to end it): once ended it is left alone, so
// its start and end do not move as old files leave Horizon, and a series
// that was over before Shield saw it is never stored.
func Events(advisories []Advisory, starts map[string]time.Time, now time.Time) []domain.Event {
	byVolcano := map[string][]Advisory{}
	for i := range advisories {
		byVolcano[advisories[i].Number] = append(byVolcano[advisories[i].Number], advisories[i])
	}
	ids := make([]string, 0, len(byVolcano))
	for id := range byVolcano {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	events := make([]domain.Event, 0, len(ids))
	for _, id := range ids {
		series := byVolcano[id]
		sort.SliceStable(series, func(i, j int) bool {
			if !series[i].Issued.Equal(series[j].Issued) {
				return series[i].Issued.Before(series[j].Issued)
			}
			return series[i].FileName < series[j].FileName
		})
		latest := series[len(series)-1]
		start, afterFinal := series[0].Issued, false
		for i := len(series) - 2; i >= 0; i-- {
			if series[i].Final() {
				start, afterFinal = series[i+1].Issued, true
				break
			}
		}
		stored, isStored := starts[id]
		if isStored && !afterFinal && !stored.IsZero() && stored.Before(start) {
			start = stored
		}
		e := event(&latest, start, now)
		if e.Status != domain.StatusActive && !isStored {
			continue
		}
		events = append(events, e)
	}
	return events
}

func event(a *Advisory, start time.Time, now time.Time) domain.Event {
	status, ended := domain.StatusActive, (*time.Time)(nil)
	switch {
	case a.Final():
		status, ended = domain.StatusResolved, &a.Issued
	case a.NextAdvisory != nil && now.After(a.NextAdvisory.Add(Grace)):
		at := a.NextAdvisory.Add(Grace)
		status, ended = domain.StatusResolved, &at
	case a.NextAdvisory == nil: // a cloud but no next advisory: stands for Grace
		if at := a.Issued.Add(Grace); now.After(at) {
			status, ended = domain.StatusResolved, &at
		}
	}
	attrs := map[string]any{
		"vnum":                a.Number,
		"volcano":             titleCase(a.Volcano),
		"advisoryNumber":      a.AdvisoryNo,
		"vaac":                "Washington",
		"identifiable":        a.Identifiable,
		"severityProvisional": true,
	}
	region := titleCase(strings.ReplaceAll(a.Region, ".", " "))
	if region != "" {
		attrs["region"] = region
	}
	if a.Source != "" {
		attrs["informationSource"] = a.Source
	}
	if a.Details != "" {
		attrs["eruptionDetails"] = a.Details
	}
	if a.SummitFt > 0 {
		attrs["summitFt"] = a.SummitFt
	}
	if a.Correction {
		attrs["correction"] = true
	}
	if a.NextAdvisory != nil {
		attrs["nextAdvisoryAt"] = a.NextAdvisory.UTC().Format(time.RFC3339)
	}
	if top, base, ok := levels(a.Clouds); ok {
		attrs["topFL"], attrs["baseFL"] = top, base
	}
	if a.MotionDeg != nil {
		attrs["motionDeg"] = *a.MotionDeg
	}
	if a.MotionKnots != nil {
		attrs["motionKt"] = *a.MotionKnots
	}
	if fcs := forecasts(a.Forecasts); len(fcs) > 0 {
		attrs["forecasts"] = fcs
	}
	title := "Volcanic ash from " + titleCase(a.Volcano)
	if region != "" {
		title += ", " + region
	}
	summary := a.Remarks
	if a.Details != "" {
		summary = strings.TrimSpace(a.Details + ". " + a.Remarks)
	}
	return domain.Event{
		SourceEventID:  a.Number,
		Type:           domain.TypeVolcanicAsh,
		Kind:           domain.KindWarning,
		Status:         status,
		Severity:       severity.Moderate.String(),
		SourceSeverity: sourceSeverity(a),
		Title:          title,
		Summary:        summary,
		Geometry:       geometry(a),
		StartedAt:      &start,
		ObservedAt:     a.ObservedAt,
		UpdatedAt:      a.Issued,
		EndedAt:        ended,
		URL:            fmt.Sprintf(PageURL, strings.ReplaceAll(strings.ToUpper(a.Volcano), " ", "")),
		Attrs:          attrs,
	}
}

// levels is the highest top and lowest base of the clouds (0 = ground).
func levels(clouds []Cloud) (top, base int, ok bool) {
	if len(clouds) == 0 {
		return 0, 0, false
	}
	base = math.MaxInt
	for _, c := range clouds {
		top = max(top, c.TopFL)
		b := c.BaseFL
		if c.BaseGround {
			b = 0
		}
		base = min(base, b)
	}
	return top, base, true
}

// sourceSeverity is the ash's vertical extent as the advisory gives it:
// "SFC/FL130", or "No ash identifiable".
func sourceSeverity(a *Advisory) string {
	top, base, ok := levels(a.Clouds)
	if !ok {
		if a.Identifiable {
			return "Ash identifiable" // its only outlines could not be drawn
		}
		return "No ash identifiable"
	}
	b := "SFC"
	if base > 0 {
		b = fmt.Sprintf("FL%03d", base)
	}
	return fmt.Sprintf("%s/FL%03d", b, top)
}

// geometry is the observed clouds, or the volcano when none is identifiable.
func geometry(a *Advisory) json.RawMessage {
	switch len(a.Clouds) {
	case 0:
		return domain.PointGeometry(a.Lon, a.Lat)
	case 1:
		return mustJSON(map[string]any{"type": "Polygon", "coordinates": [][][2]float64{a.Clouds[0].Ring}})
	}
	polys := make([][][][2]float64, len(a.Clouds))
	for i, c := range a.Clouds {
		polys[i] = [][][2]float64{c.Ring}
	}
	return mustJSON(map[string]any{"type": "MultiPolygon", "coordinates": polys})
}

// forecasts is each forecast time with its expected clouds as GeoJSON.
func forecasts(fcs []Forecast) []map[string]any {
	var out []map[string]any
	for _, f := range fcs {
		item := map[string]any{"at": f.At.UTC().Format(time.RFC3339), "ash": len(f.Clouds) > 0}
		if top, _, ok := levels(f.Clouds); ok {
			item["topFL"] = top
			item["geometry"] = geometry(&Advisory{Clouds: f.Clouds})
		}
		out = append(out, item)
	}
	return out
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // floats and strings only
	}
	return b
}

// titleCase turns "SANTA MARIA" into "Santa Maria".
func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}
