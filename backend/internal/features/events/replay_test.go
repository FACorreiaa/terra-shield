package events

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
)

// GET /v1/replay (ADR 39): `at` rounded down to the minute and passed as
// AsOf, hazards by default, the list marked as of then with current
// shapes, cached longer than the live list.
func TestReplay(t *testing.T) {
	l := &fakeLister{recs: []domain.EventRecord{rec("q", "minor", 0, 0)}}
	w := get(t, l, "/v1/replay?at=2026-11-10T08:30:45Z&country=pt", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	want := time.Date(2026, 11, 10, 8, 30, 0, 0, time.UTC)
	q := l.got
	if q.AsOf == nil || !q.AsOf.Equal(want) || q.Country != "PT" || !slices.Equal(q.Statuses, []domain.Status{domain.StatusActive}) ||
		slices.Contains(q.Types, domain.TypeConflict) || len(q.Types) != len(domain.HazardTypes()) {
		t.Fatalf("query %+v", q)
	}
	var body struct {
		AsOf      time.Time `json:"asOf"`
		Truncated bool      `json:"truncated"`
		Events    []struct {
			ID              string `json:"id"`
			GeometryCurrent bool   `json:"geometryCurrent"`
		} `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || !body.AsOf.Equal(want) || len(body.Events) != 1 || !body.Events[0].GeometryCurrent {
		t.Fatalf("%v %s", err, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Fatalf("cache %q", cc)
	}
	// The live list carries neither.
	if w := get(t, l, "/v1/events", nil); strings.Contains(w.Body.String(), "asOf") || strings.Contains(w.Body.String(), "geometryCurrent") {
		t.Fatalf("live list %s", w.Body)
	}
	if w := get(t, l, "/v1/replay?at=2026-11-10T08:30:00Z", http.Header{"Accept": {mimeGeoJSON}}); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"geometryCurrent":true`) || !strings.Contains(w.Body.String(), `"asOf":"2026-11-10T08:30:00Z"`) {
		t.Fatalf("geojson %d %s", w.Code, w.Body)
	}
	// A minute still filling, or one within the skew, is read as now and
	// cached like the live list.
	w = get(t, l, "/v1/replay?at=2026-11-16T12:00:50Z", nil)
	if cc := w.Header().Get("Cache-Control"); w.Code != http.StatusOK || cc != "public, max-age=15" ||
		!l.got.AsOf.Equal(time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("current minute %d %q %v", w.Code, cc, l.got.AsOf)
	}
	if w := get(t, l, "/v1/replay?at=2026-11-10T08:30:00Z&category=conflicts", nil); w.Code != http.StatusOK ||
		!slices.Equal(l.got.Types, []domain.EventType{domain.TypeConflict}) {
		t.Fatalf("conflicts %d %v", w.Code, l.got.Types)
	}
	if w := get(t, l, "/v1/replay?at=2026-11-10T08:30:00Z&category=ash", nil); w.Code != http.StatusOK ||
		!slices.Equal(l.got.Types, []domain.EventType{domain.TypeVolcanicAsh}) {
		t.Fatalf("ash %d %v", w.Code, l.got.Types)
	}
}

// Before the record begins an empty replay means "no record", so the answer
// says when that is, until the record covers the whole window.
func TestReplayRecordedSince(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		name  string
		first time.Time
		want  string // "" = left out
	}{
		{"rounded up: the minute it fell in could not show it", at("2026-11-13T10:49:06Z"), "2026-11-13T10:50:00Z"},
		{"on the minute", at("2026-11-13T10:49:00Z"), "2026-11-13T10:49:00Z"},
		{"covers the window exactly", now.Add(-ReplayWindow), ""},
		{"just short of the window", now.Add(-ReplayWindow + time.Minute), "2026-08-18T12:01:00Z"},
		{"older than the window", now.Add(-200 * 24 * time.Hour), ""},
		{"nothing seen yet: after every minute asked for", time.Time{}, "2026-11-16T12:01:00Z"},
	} {
		l := &fakeLister{first: c.first}
		for _, accept := range []string{mimeJSON, mimeGeoJSON} {
			w := get(t, l, "/v1/replay?at=2026-11-10T08:30:00Z", http.Header{"Accept": {accept}})
			var body struct {
				RecordedSince string `json:"recordedSince"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || body.RecordedSince != c.want {
				t.Errorf("%s (%s): %d %v %q, want %q", c.name, accept, w.Code, err, body.RecordedSince, c.want)
			}
		}
		if w := get(t, l, "/v1/events", nil); strings.Contains(w.Body.String(), "recordedSince") {
			t.Errorf("%s: live list %s", c.name, w.Body)
		}
	}
}

func TestParseReplayQuery(t *testing.T) {
	for _, c := range []struct {
		at, code string
		extra    url.Values
		ok       bool
	}{
		{at: "2026-11-16T12:00:30Z", ok: true},               // now, to the minute
		{at: "2026-11-16T12:00:59Z", ok: true},               // within the skew
		{at: "2026-11-16T12:02:00Z", code: CodeReplayFuture}, // ahead
		{at: "2026-08-18T12:00:00Z", ok: true},               // exactly 90 days
		{at: "2026-08-18T11:59:00Z", code: CodeReplayTooOld}, // beyond
		{at: ""},          // required
		{at: "yesterday"}, // not RFC 3339
		{at: "2026-11-10T00:00:00Z", extra: url.Values{"status": {"resolved"}}}, // replay is what was active
		{at: "2026-11-10T00:00:00Z", extra: url.Values{"status": {""}}, ok: true},
		{at: "2026-11-10T00:00:00Z", extra: url.Values{"status": {"active"}}, ok: true},
		{at: "2026-11-10T00:00:00Z", extra: url.Values{"limit": {"0"}}}, // the list's own checks
	} {
		v := url.Values{}
		if c.at != "" {
			v.Set("at", c.at)
		}
		for k, vs := range c.extra {
			v[k] = vs
		}
		rq, err := ParseReplayQuery(v, now)
		if c.ok {
			if err != nil || rq.Query.AsOf == nil || rq.Query.AsOf.Second() != 0 {
				t.Errorf("%s: %+v %v", c.at, rq, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s %v: accepted", c.at, c.extra)
			continue
		}
		if c.code != "" {
			w := get(t, &fakeLister{}, "/v1/replay?"+v.Encode(), nil)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"code":"`+c.code+`"`) {
				t.Errorf("%s: %d %s", c.at, w.Code, w.Body)
			}
		}
	}
}
