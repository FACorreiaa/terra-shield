package vaac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, name string) Advisory {
	t.Helper()
	a, err := ParseAdvisory(read(t, name))
	if err != nil {
		t.Fatal(name, err)
	}
	return a
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// The page of 2026-12-02 links 352 advisories, each twice.
func TestParseList(t *testing.T) {
	l := ParseList(read(t, "messages.html"))
	if len(l) != 352 {
		t.Fatalf("%d listed", len(l))
	}
	first := l[0]
	if first.Name != "FVXX23_20261202_1055" && !strings.HasPrefix(first.Name, "FVXX") {
		t.Fatalf("%+v", first)
	}
	for _, x := range l {
		if !strings.HasSuffix(x.Path, x.Name+".xml") || x.Issued.Format("20060102_1504") != x.Name[7:] {
			t.Fatalf("%+v", x)
		}
	}
	if len(ParseList([]byte("<html>no links</html>"))) != 0 {
		t.Fatal("links from nothing")
	}
}

// Santa María, 2026-12-02 10:24: one cloud from the surface to FL130,
// positions written lat-lon, three forecasts.
func TestParseAdvisory(t *testing.T) {
	a := parse(t, "santa-maria.xml")
	if a.Volcano != "SANTA MARIA" || a.Number != "342030" || a.Region != "GUATEMALA" || a.Lat != 14.75 || a.Lon != -91.55 ||
		a.SummitFt != 12287 || a.AdvisoryNo != "2026/730" || !a.Issued.Equal(at("2026-12-02T10:24:00Z")) ||
		!a.ObservedAt.Equal(at("2026-12-02T09:50:00Z")) || a.Correction || !a.Identifiable || a.Final() {
		t.Fatalf("%+v", a)
	}
	if len(a.Clouds) != 1 || a.Clouds[0].TopFL != 130 || !a.Clouds[0].BaseGround || a.Clouds[0].Ring[0] != [2]float64{-91.7, 14.8} ||
		a.Clouds[0].Ring[0] != a.Clouds[0].Ring[len(a.Clouds[0].Ring)-1] {
		t.Fatalf("clouds %+v", a.Clouds)
	}
	if *a.MotionDeg != 225 || *a.MotionKnots != 10 || a.NextAdvisory == nil || !a.NextAdvisory.Equal(at("2026-12-02T16:30:00Z")) {
		t.Fatalf("motion %v %v next %v", a.MotionDeg, a.MotionKnots, a.NextAdvisory)
	}
	if len(a.Forecasts) != 3 || !a.Forecasts[2].At.Equal(at("2026-12-03T04:00:00Z")) || len(a.Forecasts[0].Clouds) != 1 {
		t.Fatalf("forecasts %+v", a.Forecasts)
	}

	two := parse(t, "two-clouds.xml")
	if len(two.Clouds) != 2 || !strings.Contains(string(geometry(&two)), `"MultiPolygon"`) {
		t.Fatalf("two clouds %d %s", len(two.Clouds), geometry(&two))
	}

	final := parse(t, "final.xml")
	if !final.Final() || final.NextAdvisory != nil || len(final.Clouds) != 0 || final.Volcano != "POPOCATEPETL" {
		t.Fatalf("final %+v", final)
	}
	for _, f := range final.Forecasts {
		if f.Status != "NO_VOLCANIC_ASH_EXPECTED" || len(f.Clouds) != 0 {
			t.Fatalf("final forecast %+v", f)
		}
	}

	// An outline that is a line at the summit is skipped, not fatal: the
	// advisory's other cloud stays.
	line := parse(t, "line-cloud.xml")
	if len(line.Clouds) != 1 || line.Clouds[0].TopFL != 150 || line.Final() {
		t.Fatalf("line cloud %+v", line.Clouds)
	}
	// An empty forecast element is a time not given.
	if ef := parse(t, "empty-forecast.xml"); len(ef.Forecasts) != 2 {
		t.Fatalf("empty forecast %+v", ef.Forecasts)
	}
	good := string(read(t, "santa-maria.xml"))
	// A forecast that cannot be read is left out; the observation stays.
	bad := strings.Replace(good, "<gml:timePosition>2026-12-02T16:00:00Z</gml:timePosition>", "<gml:timePosition>soon</gml:timePosition>", 1)
	if bad == good {
		t.Fatal("fixture edit missed")
	}
	if fb, err := ParseAdvisory([]byte(bad)); err != nil || len(fb.Forecasts) != 2 || len(fb.Clouds) != 1 {
		t.Fatalf("bad forecast: %v %+v", err, fb.Forecasts)
	}
	// Ash identifiable but no drawable cloud, and no next time: not final.
	if (&Advisory{Identifiable: true}).Final() || !(&Advisory{}).Final() {
		t.Fatal("final rule")
	}
	if cor := parse(t, "purace-747-cor.xml"); !cor.Correction || cor.AdvisoryNo != "2026/747" {
		t.Fatalf("correction %+v", cor)
	}
}

// Unreadable: empty, a drill, a volcano without a number, a limit in
// meters.
func TestParseAdvisoryFaults(t *testing.T) {
	good := string(read(t, "santa-maria.xml"))
	for name, body := range map[string]string{
		"empty":     "",
		"drill":     strings.Replace(good, `permissibleUsage="OPERATIONAL"`, `permissibleUsage="NON-OPERATIONAL"`, 1),
		"no number": strings.Replace(good, "SANTA MARIA 342030", "SANTA MARIA", 1),
		"meters":    strings.Replace(good, `upperLimit uom="FL">130`, `upperLimit uom="M">4000`, 1),
		"position":  strings.Replace(good, "<gml:pos>14.750 -91.550</gml:pos>", "<gml:pos>14.750</gml:pos>", 1),
		"next time": strings.Replace(good, "<gml:timePosition indeterminatePosition=\"before\">2026-12-02T16:30:00Z", "<gml:timePosition indeterminatePosition=\"before\">later", 1),
	} {
		if body == good {
			t.Fatalf("%s: fixture edit missed", name)
		}
		if _, err := ParseAdvisory([]byte(body)); err == nil {
			t.Errorf("%s parsed", name)
		}
	}
}

func TestEvent(t *testing.T) {
	a := parse(t, "santa-maria.xml")
	now := at("2026-12-02T11:00:00Z")
	e := Events([]Advisory{a}, nil, now)[0]
	if e.SourceEventID != "342030" || e.Type != domain.TypeVolcanicAsh || e.Kind != domain.KindWarning || e.Status != domain.StatusActive ||
		e.Severity != "moderate" || e.SourceSeverity != "SFC/FL130" || e.Title != "Volcanic ash from Santa Maria, Guatemala" ||
		e.URL != "https://www.ospo.noaa.gov/products/atmosphere/vaac/volcanoes/SANTAMARIA.html" ||
		!e.UpdatedAt.Equal(a.Issued) || !e.ObservedAt.Equal(a.ObservedAt) || !strings.HasPrefix(e.Summary, "VA EMS OBS. VA EMS OBS IN STLT IMG") {
		t.Fatalf("%+v", e)
	}
	if e.Attrs["vnum"] != "342030" || e.Attrs["topFL"] != 130 || e.Attrs["baseFL"] != 0 || e.Attrs["nextAdvisoryAt"] != "2026-12-02T16:30:00Z" ||
		e.Attrs["severityProvisional"] != true || e.Attrs["motionDeg"] != 225.0 {
		t.Fatalf("attrs %+v", e.Attrs)
	}
	b, err := json.Marshal(e.Attrs["forecasts"])
	if err != nil || !strings.Contains(string(b), `"at":"2026-12-02T16:00:00Z"`) || !strings.Contains(string(b), `"type":"Polygon"`) {
		t.Fatalf("forecasts %s %v", b, err)
	}
	var g struct {
		Type        string
		Coordinates [][][2]float64
	}
	if err := json.Unmarshal(e.Geometry, &g); err != nil || g.Type != "Polygon" || g.Coordinates[0][0] != [2]float64{-91.7, 14.8} {
		t.Fatalf("geometry %s", e.Geometry)
	}

	// Past its next advisory plus Grace with nothing new: ended then.
	stored := map[string]time.Time{"342030": at("2026-12-01T03:40:00Z")}
	late := Events([]Advisory{a}, stored, at("2026-12-02T23:00:00Z"))[0]
	if late.Status != domain.StatusResolved || !late.EndedAt.Equal(at("2026-12-02T22:30:00Z")) {
		t.Fatalf("late %s %v", late.Status, late.EndedAt)
	}
	// A final advisory ends it at its issue, with the volcano as geometry.
	f := parse(t, "final.xml")
	if got := Events([]Advisory{f}, nil, now); len(got) != 0 {
		t.Fatalf("a series over before Shield saw it is stored: %+v", got)
	}
	fe := Events([]Advisory{f}, map[string]time.Time{"341090": at("2026-12-01T16:43:00Z")}, now)[0]
	if fe.Status != domain.StatusResolved || !fe.EndedAt.Equal(f.Issued) || !strings.Contains(string(fe.Geometry), `"Point"`) ||
		fe.SourceSeverity != "No ash identifiable" {
		t.Fatalf("final %+v", fe)
	}
}

// The series starts after the last final; a stored start that is earlier
// is kept; the later of two issues (a correction) wins.
func TestEventsSeries(t *testing.T) {
	adv := func(issued string, final bool) Advisory {
		a := Advisory{Volcano: "FUEGO", Number: "342090", Issued: at(issued), ObservedAt: at(issued)}
		if !final {
			next := at(issued).Add(6 * time.Hour)
			a.NextAdvisory = &next
			a.Clouds = []Cloud{{Ring: [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 0}}, TopFL: 100, BaseGround: true}}
		}
		return a
	}
	now := at("2026-12-02T12:00:00Z")
	series := []Advisory{
		adv("2026-12-02T06:00:00Z", false), adv("2026-12-01T00:00:00Z", false),
		adv("2026-12-01T12:00:00Z", true), adv("2026-12-01T18:00:00Z", false),
	}
	e := Events(series, nil, now)[0]
	if !e.StartedAt.Equal(at("2026-12-01T18:00:00Z")) || !e.UpdatedAt.Equal(at("2026-12-02T06:00:00Z")) || e.Status != domain.StatusActive {
		t.Fatalf("start %v updated %v %s", e.StartedAt, e.UpdatedAt, e.Status)
	}
	e = Events(series[:1], map[string]time.Time{"342090": at("2026-11-20T00:00:00Z")}, now)[0]
	if !e.StartedAt.Equal(at("2026-11-20T00:00:00Z")) {
		t.Fatalf("stored start %v", e.StartedAt)
	}
	// A final in view starts a new series: the old stored start is not kept.
	e = Events(series, map[string]time.Time{"342090": at("2026-11-20T00:00:00Z")}, now)[0]
	if !e.StartedAt.Equal(at("2026-12-01T18:00:00Z")) {
		t.Fatalf("start after a final %v", e.StartedAt)
	}
	// Equal issue times: the later file wins, whatever the input order.
	x, y := adv("2026-12-02T06:00:00Z", false), adv("2026-12-02T06:00:00Z", false)
	x.FileName, y.FileName, y.AdvisoryNo = "FVXX20_20261202_0600", "FVXX21_20261202_0600", "later"
	for _, in := range [][]Advisory{{x, y}, {y, x}} {
		if e := Events(in, nil, now)[0]; e.Attrs["advisoryNumber"] != "later" {
			t.Fatalf("tie %v", e.Attrs["advisoryNumber"])
		}
	}
	normal, cor := parse(t, "purace-747.xml"), parse(t, "purace-747-cor.xml")
	e = Events([]Advisory{cor, normal}, nil, at("2026-11-23T04:00:00Z"))[0]
	if e.Attrs["correction"] != true || !e.UpdatedAt.Equal(cor.Issued) {
		t.Fatalf("correction %+v", e.Attrs)
	}
}

type fakeStore struct {
	mu       sync.Mutex
	got      []domain.Event
	starts   map[string]time.Time
	observed map[string]time.Time
	ended    map[string]time.Time
}

func (f *fakeStore) Upsert(_ context.Context, _ string, events []domain.Event) (int, error) {
	f.got = events
	return len(events), nil
}

func (*fakeStore) Delete(context.Context, string, []string) (int, error) { return 0, nil }

func (f *fakeStore) ActiveStarts(context.Context, string) (map[string]time.Time, error) {
	return f.starts, nil
}

func (f *fakeStore) ActiveObserved(context.Context, string) (map[string]time.Time, error) {
	return f.observed, nil
}

func (f *fakeStore) ResolveEach(_ context.Context, _ string, ends map[string]time.Time) (int, error) {
	for id, t := range ends {
		if f.ended == nil {
			f.ended = map[string]time.Time{}
		}
		f.ended[id] = t
	}
	return len(ends), nil
}

var _ Store = (*fakeStore)(nil)

// A poll reads the files issued within Horizon once each. A file that
// cannot be read (an HTTP error, a body that does not parse) is skipped,
// retried after RetryUnreadable, and holds back the endings for silence;
// once every file is read, a stored active volcano no advisory names ends.
func TestPoll(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{
		"FVXX23_20261202_1024": read(t, "santa-maria.xml"),
		"FVXX25_20261202_0416": read(t, "final.xml"),
		"FVXX24_20261202_0940": {},                            // does not parse
		"FVXX20_20261123_0322": read(t, "purace-747-cor.xml"), // beyond Horizon: never fetched
	}
	const missing = "FVXX26_20261202_0900" // listed, answers 404
	hits := map[string]int{}
	page := atomicPage{}
	links := func(names ...string) string {
		var b strings.Builder
		for _, name := range names {
			fmt.Fprintf(&b, `<a href="/products/atmosphere/vaac/volcanoes/xml_files/%s.xml">XML</a>`, name)
		}
		return b.String()
	}
	page.set(links("FVXX23_20261202_1024", "FVXX25_20261202_0416", "FVXX24_20261202_0940", "FVXX20_20261123_0322", missing))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/messages.html" {
			_, _ = w.Write([]byte(page.get()))
			return
		}
		name := strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], ".xml")
		mu.Lock()
		defer mu.Unlock()
		hits[name]++
		body, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	store := &fakeStore{
		starts:   map[string]time.Time{"342030": at("2026-12-01T03:40:00Z")},
		observed: map[string]time.Time{"342030": at("2026-12-01T00:00:00Z"), "999999": at("2026-11-30T00:00:00Z")},
	}
	s := New(fetch.New(fetch.Options{HostGap: time.Millisecond}), store, nil)
	s.listURL, s.fileBase = srv.URL+"/messages.html", srv.URL
	now := at("2026-12-02T11:00:00Z")
	s.now = func() time.Time { return now }
	for range 2 {
		if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]int{"FVXX23_20261202_1024": 1, "FVXX25_20261202_0416": 1, "FVXX24_20261202_0940": 1, missing: 1}
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("hits %v", hits)
	}
	// Santa María only: Popocatépetl's series ended before Shield stored it.
	if len(store.got) != 1 || store.got[0].SourceEventID != "342030" || store.ended != nil {
		t.Fatalf("stored %d, ended %v", len(store.got), store.ended)
	}

	// An hour on, the unparsable file is fetched again and now reads; the
	// 404 has left the page. Every file read: the unheard volcano ends.
	mu.Lock()
	files["FVXX24_20261202_0940"] = read(t, "purace-747.xml")
	mu.Unlock()
	page.set(links("FVXX23_20261202_1024", "FVXX25_20261202_0416", "FVXX24_20261202_0940", "FVXX20_20261123_0322"))
	now = now.Add(RetryUnreadable)
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if hits["FVXX24_20261202_0940"] != 2 || !reflect.DeepEqual(store.ended, map[string]time.Time{"999999": at("2026-11-30T00:00:00Z")}) {
		t.Fatalf("hits %v, ended %v", hits, store.ended)
	}

	// A page with no links fails the poll and ends nothing.
	store.ended = nil
	page.set("<html></html>")
	if _, err := s.Poll(t.Context(), domain.Validators{}); err == nil || store.ended != nil {
		t.Fatalf("empty page: %v, ended %v", err, store.ended)
	}
	if info := New(nil, nil, nil).Info(); info.ID != ID || !info.NonHazard || info.OfficialWarnings || len(info.Coverage) != 0 {
		t.Fatalf("%+v", info)
	}
}

type atomicPage struct {
	mu sync.Mutex
	s  string
}

func (p *atomicPage) set(s string) { p.mu.Lock(); p.s = s; p.mu.Unlock() }

func (p *atomicPage) get() string { p.mu.Lock(); defer p.mu.Unlock(); return p.s }

// A cloud drawn across the antimeridian would circle the globe flat: it is
// skipped like an outline with no area, never stored.
func TestCloudSkipped(t *testing.T) {
	limits := func(posList string) *xmlCloud {
		return &xmlCloud{Upper: xmlLimit{UOM: "FL", Value: "300"}, Lower: xmlLimit{Value: "SFC"}, PosList: []string{posList}}
	}
	for name, posList := range map[string]string{
		"antimeridian": "51.0 179.5 52.0 -179.5 51.5 -179.0 51.0 179.5",
		"line":         "14.0 -91.0 14.1 -91.0 14.0 -91.0",
	} {
		if _, err := cloud(limits(posList)); !errors.Is(err, errSkipCloud) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if c, err := cloud(limits("19.4 -155.3 19.6 -155.1 19.3 -155.0 19.4 -155.3")); err != nil || c.TopFL != 300 || !c.BaseGround {
		t.Fatalf("%+v %v", c, err)
	}
}

// A refusal on a file (403, like the directory) fails the poll rather than
// parking every file and reporting success while reading nothing.
func TestPollFailsOnRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/messages.html" {
			_, _ = w.Write([]byte(`<a href="/products/atmosphere/vaac/volcanoes/xml_files/FVXX23_20261202_1024.xml">XML</a>`))
			return
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()
	store := &fakeStore{observed: map[string]time.Time{"999999": at("2026-11-30T00:00:00Z")}}
	s := New(fetch.New(fetch.Options{HostGap: time.Millisecond}), store, nil)
	s.listURL, s.fileBase = srv.URL+"/messages.html", srv.URL
	s.now = func() time.Time { return at("2026-12-02T11:00:00Z") }
	if _, err := s.Poll(t.Context(), domain.Validators{}); err == nil || store.ended != nil || store.got != nil {
		t.Fatalf("refusal: %v, ended %v, stored %v", err, store.ended, store.got)
	}
}

// On by the owner's call (2026-12-12; ADR 38), with NOAA's terms still
// unconfirmed in writing: switching it off again is a license decision, not a fix.
func TestOnByTheOwnersCall(t *testing.T) {
	if info := New(nil, nil, nil).Info(); !info.Enabled || !info.NonHazard {
		t.Fatalf("enabled %v, non-hazard %v", info.Enabled, info.NonHazard)
	}
}
