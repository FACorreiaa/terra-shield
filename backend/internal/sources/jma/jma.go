// Package jma adapts the official typhoon forecasts of the Japan
// Meteorological Agency, the WMO regional centre for the western North
// Pacific (RSMC Tokyo): each storm's analysis and its 70% forecast
// circles out to 120 hours, from JMA's disaster-information XML. Public
// Data License 1.0, compatible with CC BY 4.0; no key (ADR 37).
//
// The irregular-product Atom feed lists each report as one data file
// (VPTW60–65, one slot per storm). One stored event is one storm, keyed
// by JMA's EventID, kind forecast: the cone drawn from the forecast
// circles is its geometry and its pin is the analyzed center. A storm
// ends when JMA's report says it dissipated or will not form, or when it
// has had no report for a day.
package jma

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
	"shield/internal/ingest"
	"shield/internal/metrics"
)

// ID is the source key.
const ID = "jma"

const (
	// FeedURL is the high-frequency feed of irregular products: updated
	// every minute, holding at least the last 10 minutes of entries.
	FeedURL = "https://www.data.jma.go.jp/developer/xml/feed/extra.xml"
	// LongFeedURL holds every entry of the last few days, updated hourly
	// (about 3.7 MB). Read at start and hourly, so a missed minute or a
	// restart never loses a report.
	LongFeedURL = "https://www.data.jma.go.jp/developer/xml/feed/extra_l.xml"
	// PollInterval matches the high-frequency feed, which keeps only ten
	// minutes of entries.
	PollInterval = time.Minute
	longEvery    = time.Hour
	// longRetry is the wait after a failed long-feed read (3.7 MB; JMA
	// blocks an IP past 10 GB a day).
	longRetry = 10 * time.Minute
	// staleAfter ends a storm with no report: JMA reports every 3 hours
	// (hourly near Japan), so a day is eight missed reports.
	staleAfter = 24 * time.Hour
	// remember is how long read files and reports are kept in memory,
	// past the long feed's few days.
	remember = 8 * 24 * time.Hour
	// trustLong is how recent the last long-feed read must be for silence
	// to end a storm.
	trustLong = 2 * longEvery
	host      = "www.data.jma.go.jp"
)

// Store is where the adapter writes.
type Store interface {
	ingest.EventStore
	ActiveIDs(ctx context.Context, sourceID string) ([]string, error)
	Resolve(ctx context.Context, sourceID string, sourceEventIDs []string, at time.Time) (int, error)
}

// Source is the JMA adapter.
type Source struct {
	url, longURL string
	client       *fetch.Client
	store        Store
	logger       *slog.Logger
	now          func() time.Time
	allowed      func(*url.URL) bool // which data links are followed

	mu       sync.Mutex
	read     map[string]time.Time    // data files read, never fetched again (JMA blocks 10 GB a day)
	retry    map[string]entry        // data files that failed to fetch: asked again every poll
	reports  map[string][]*report    // every report read, by EventID
	canceled map[string]map[int]bool // withdrawn serials (取消), by EventID
	longV    domain.Validators
	longRead time.Time // last successful long-feed read; zero until one
	longNext time.Time // when to read the long feed next
}

// New builds the adapter.
func New(client *fetch.Client, store Store, logger *slog.Logger) *Source {
	return &Source{
		url: FeedURL, longURL: LongFeedURL, client: client, store: store, logger: logger, now: time.Now,
		allowed:  func(u *url.URL) bool { return u.Scheme == "https" && u.Host == host },
		read:     map[string]time.Time{},
		retry:    map[string]entry{},
		reports:  map[string][]*report{},
		canceled: map[string]map[int]bool{},
	}
}

// Info implements ingest.Source.
func (s *Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		ID:           ID,
		Name:         "Japan Meteorological Agency (RSMC Tokyo)",
		URL:          "https://www.jma.go.jp/jma/indexe.html",
		License:      "Public Data License 1.0 (compatible with CC BY 4.0)",
		Attribution:  "Based on Japan Meteorological Agency typhoon information (cone drawn by Evenwatch from JMA's forecast circles)",
		TermsURL:     "https://www.jma.go.jp/jma/en/copyright.html",
		Scope:        "Official typhoon forecasts (track and 70% forecast circles) for the western North Pacific and the South China Sea",
		Cadence:      "every 3 hours per storm; hourly near Japan",
		PollInterval: PollInterval,
		Enabled:      true,
	}
}

// Poll implements ingest.Source.
func (s *Source) Poll(ctx context.Context, v domain.Validators) (ingest.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()

	resp, err := s.client.Get(ctx, s.url, v)
	if err != nil {
		return ingest.Result{}, err
	}
	longDue := !now.Before(s.longNext)
	if resp.NotModified && !longDue && len(s.retry) == 0 {
		return ingest.Result{Validators: resp.Validators, NotModified: true}, nil
	}
	var entries []entry
	if !resp.NotModified {
		if entries, _, err = parseFeed(resp.Body); err != nil {
			return ingest.Result{}, err
		}
	}
	if longDue {
		long, err := s.readLong(ctx)
		if err != nil {
			// The short feed still serves; endings by silence wait for it.
			s.longNext = now.Add(longRetry)
			s.logger.Warn("jma long feed unavailable", "err", err)
		} else {
			s.longRead, s.longNext = now, now.Add(longEvery)
		}
		entries = append(long, entries...)
	}
	for _, e := range s.retry {
		entries = append(entries, e)
	}

	unreadable, err := s.readReports(ctx, fresh(entries, now), now)
	if err != nil {
		return ingest.Result{}, err
	}
	s.forget(now)

	stored, err := s.store.ActiveIDs(ctx, ID)
	if err != nil {
		return ingest.Result{}, err
	}
	active := make(map[string]bool, len(stored))
	for _, id := range stored {
		active[id] = true
	}

	ids := make([]string, 0, len(s.reports))
	for id := range s.reports {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	latest := make(map[string]*report, len(ids))
	var events []domain.Event
	endAt := map[string]time.Time{}
	for _, id := range ids {
		r := s.latest(id)
		if r == nil {
			continue
		}
		latest[id] = r
		if !active[id] && (r.ended() || now.Sub(r.Issued) > staleAfter) {
			continue // ended (by JMA or by silence), or never stored: never revived from old news
		}
		if len(r.Fixes) == 0 { // a dissipation report with no center: it only ends the storm
			endAt[id] = r.Issued
			continue
		}
		e, err := build(r)
		if err != nil {
			metrics.SourceSkipped.WithLabelValues(ID, "unreadable").Inc()
			s.logger.Warn("jma storm unreadable; kept as stored", "storm", id, "err", err)
			unreadable = true
			continue
		}
		events = append(events, e)
		if r.ended() {
			endAt[id] = r.Issued
		}
	}
	n, err := s.store.Upsert(ctx, ID, events)
	if err != nil {
		return ingest.Result{}, err
	}

	// Silence ends a storm only on a recent, complete reading: the long
	// feed read within trustLong, no file outstanding, none unreadable.
	pending := len(s.retry) > 0
	if !s.longRead.IsZero() && now.Sub(s.longRead) < trustLong && !pending && !unreadable {
		for _, id := range stored {
			if _, ok := endAt[id]; ok {
				continue
			}
			if r := latest[id]; r == nil || now.Sub(r.Issued) > staleAfter {
				endAt[id] = now
				s.logger.Info("jma storm silent for a day; ended", "storm", id)
			}
		}
	}
	ended := 0
	for _, id := range sortedKeys(endAt) {
		at := endAt[id]
		if at.After(now) {
			at = now
		}
		k, err := s.store.Resolve(ctx, ID, []string{id}, at)
		if err != nil {
			return ingest.Result{}, err
		}
		ended += k
	}

	validators := resp.Validators
	if pending {
		validators = domain.Validators{} // an unchanged feed must not hide a file still to read
	}
	return ingest.Result{Validators: validators, Upserted: n + ended}, nil
}

// readLong reads the long feed with its own validators; nil entries and
// no error when it is unchanged. A body that is not an Atom feed with
// entries is an error: an empty or foreign page must never read as "no
// storm has a report" and end them all.
func (s *Source) readLong(ctx context.Context) ([]entry, error) {
	resp, err := s.client.Get(ctx, s.longURL, s.longV)
	if err != nil {
		return nil, err
	}
	if resp.NotModified {
		return nil, nil
	}
	entries, total, err := parseFeed(resp.Body)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, errors.New("jma long feed: no entries")
	}
	s.longV = resp.Validators
	return entries, nil
}

// fresh drops entries posted longer ago than staleAfter: their storms are
// over or have newer reports, and a restart need not fetch days of files.
func fresh(entries []entry, now time.Time) []entry {
	out := entries[:0:0]
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.Link] {
			continue
		}
		seen[e.Link] = true
		if at, err := time.Parse(time.RFC3339, e.Updated); err == nil && now.Sub(at) > staleAfter {
			continue
		}
		out = append(out, e)
	}
	return out
}

// readReports fetches every data file not read before. A file that fails
// to fetch is kept in retry and asked for again every poll; while any is
// outstanding, silence ends nothing. unreadable: a file was read but not
// understood.
func (s *Source) readReports(ctx context.Context, entries []entry, now time.Time) (unreadable bool, err error) {
	for i, e := range entries {
		if _, ok := s.read[e.Link]; ok {
			delete(s.retry, e.Link)
			continue
		}
		u, perr := url.Parse(e.Link)
		if perr != nil || !s.allowed(u) {
			metrics.SourceSkipped.WithLabelValues(ID, "foreign_link").Inc()
			s.logger.Warn("jma link not followed", "link", e.Link)
			s.read[e.Link] = now
			continue
		}
		resp, ferr := s.client.Get(ctx, e.Link, domain.Validators{})
		var status *fetch.StatusError
		switch {
		case errors.As(ferr, &status) && status.Status == http.StatusTooManyRequests:
			for _, rest := range entries[i:] {
				if _, ok := s.read[rest.Link]; !ok {
					s.retry[rest.Link] = rest
				}
			}
			return false, ferr // JMA asks us to slow down: the poll backs off
		case ferr != nil:
			s.retry[e.Link] = e
			s.logger.Warn("jma report unavailable; asked again next poll", "link", e.Link, "err", ferr)
			continue
		}
		delete(s.retry, e.Link)
		s.read[e.Link] = now
		r, rerr := parseReport(resp.Body)
		switch {
		case errors.Is(rerr, errNotLive):
			continue
		case rerr != nil:
			unreadable = true
			metrics.SourceSkipped.WithLabelValues(ID, "unreadable").Inc()
			s.logger.Warn("jma report unreadable; skipped", "link", e.Link, "err", rerr)
			continue
		case r.InfoType == infoCancel:
			metrics.SourceSkipped.WithLabelValues(ID, "canceled").Inc()
			s.logger.Warn("jma report canceled; the storm falls back to its previous report", "storm", r.EventID, "serial", r.Serial)
			if s.canceled[r.EventID] == nil {
				s.canceled[r.EventID] = map[int]bool{}
			}
			s.canceled[r.EventID][r.Serial] = true
			continue
		}
		s.reports[r.EventID] = append(s.reports[r.EventID], r)
	}
	return unreadable, nil
}

// latest is the storm's newest report that was not withdrawn; nil when
// every one was.
func (s *Source) latest(id string) *report {
	var best *report
	for _, r := range s.reports[id] {
		if s.canceled[id][r.Serial] {
			continue
		}
		if best == nil || r.later(best) {
			best = r
		}
	}
	return best
}

// forget drops files, retries and reports older than the long feed can
// hold.
func (s *Source) forget(now time.Time) {
	for link, at := range s.read {
		if now.Sub(at) > remember {
			delete(s.read, link)
		}
	}
	for link, e := range s.retry {
		if at, err := time.Parse(time.RFC3339, e.Updated); err == nil && now.Sub(at) > staleAfter {
			delete(s.retry, link) // too old to matter: fresh would skip it anyway
		}
	}
	for id, rs := range s.reports {
		kept := rs[:0]
		for _, r := range rs {
			if now.Sub(r.Issued) <= remember {
				kept = append(kept, r)
			}
		}
		if len(kept) == 0 {
			delete(s.reports, id)
			delete(s.canceled, id)
			continue
		}
		s.reports[id] = kept
	}
}

func sortedKeys(m map[string]time.Time) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
