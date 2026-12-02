package jma

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
)

// Fixtures are JMA's official samples (xml.kishou.go.jp,
// jmaxml_20261118_Samples.zip; testdata/README.md):
//
//	10_04_01  2017 Typhoon No. 18 (Talim), report 1: a depression expected to form
//	10_04_04  the same storm, report 55: a very strong typhoon, storm-warning area at 120 h
//	10_04_08  the same storm, report 143: dissipated (extratropical)
//	10_05_01  2020 example depression TC2001, report 3
//	10_05_02  the same report, corrected (訂正)
//	10_05_05  depression TC2002: formation no longer likely
//	10_05_06  depression TC2003, report 1 (slot VPTW62)
const (
	talimFirst   = "10_04_01_170908_VPTW60.xml"
	talim        = "10_04_04_170913_VPTW60.xml"
	talimEnd     = "10_04_08_170918_VPTW60.xml"
	td2001       = "10_05_01_200826_VPTW60.xml"
	td2001Fix    = "10_05_02_200826_VPTW60.xml"
	td2002End    = "10_05_05_200826_VPTW61.xml"
	td2003       = "10_05_06_200826_VPTW62.xml"
	recordedFeed = "extra_20261202.xml"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustReport(t *testing.T, name string) *report {
	t.Helper()
	r, err := parseReport(fixture(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return r
}

func TestParseTyphoon(t *testing.T) {
	r := mustReport(t, talim)
	// EventID and the typhoon number are two schemes: 18th typhoon of
	// 2017, 25th disturbance JMA tracked.
	if r.EventID != "TC1725" || r.Number != "1718" || r.Name != "TALIM" || r.Serial != 55 || r.InfoType != infoIssued {
		t.Fatalf("head %+v", r)
	}
	if r.ended() {
		t.Fatal("a typhoon report read as ended")
	}
	a := r.Fixes[0]
	if a.Tau != 0 || a.Lat != 25.5 || a.Lon != 125.5 || a.Class != "TY" || a.Intensity != "非常に強い" ||
		a.WindKt != 85 || a.GustKt != 120 || a.Pressure != 950 || a.Direction != "北北西" || a.SpeedKt != 6 {
		t.Fatalf("analysis %+v", a)
	}
	if !slices.Equal(a.Storm, []axis{{Km: 150}}) || !slices.Equal(a.Gale, []axis{{Km: 390}}) || len(a.Circle) != 0 {
		t.Fatalf("analysis areas: storm %v gale %v circle %v", a.Storm, a.Gale, a.Circle)
	}
	want := time.Date(2017, 9, 13, 12, 0, 0, 0, time.UTC)
	if !a.At.Equal(want) {
		t.Fatalf("analysis at %v, want %v", a.At, want)
	}
	last := r.Fixes[len(r.Fixes)-1]
	if last.Tau != 120 || last.Class != "LOW" || maxKm(last.Circle) != 650 || maxKm(last.Storm) != 800 || last.WindKt != 55 {
		t.Fatalf("120 h forecast %+v", last)
	}
	// Reported hourly near Japan: an estimated position one hour on, a
	// point with no circle, before the forecasts.
	if e := r.Fixes[1]; !e.Estimate || e.Tau != 1 || len(e.Circle) != 0 {
		t.Fatalf("estimate %+v", e)
	}
	for i := 1; i < len(r.Fixes); i++ {
		f := r.Fixes[i]
		if f.Tau <= r.Fixes[i-1].Tau || !f.At.Equal(a.At.Add(time.Duration(f.Tau)*time.Hour)) || (!f.Estimate && len(f.Circle) == 0) {
			t.Fatalf("forecast %d: %+v", i, f)
		}
	}
}

func TestParseDepressionAndCorrection(t *testing.T) {
	r := mustReport(t, td2001)
	if r.EventID != "TC2001" || r.Name != "" || r.Number != "" || r.Remark != "台風発生予想" || r.ended() {
		t.Fatalf("depression %+v", r)
	}
	if r.Fixes[0].Class != "TD" || r.Fixes[0].Pressure != 1002 || r.Fixes[4].Tau != 72 || r.Fixes[4].Pressure != 999 {
		t.Fatalf("depression fixes %+v", r.Fixes)
	}
	// The correction changes the 72 h and 96 h pressures, 999 to 986.
	fixed := mustReport(t, td2001Fix)
	if fixed.InfoType != infoCorrection || fixed.Serial != r.Serial || fixed.Fixes[4].Pressure != 986 {
		t.Fatalf("correction %+v", fixed)
	}
	if !fixed.later(r) || r.later(fixed) {
		t.Fatal("a correction must supersede the report it corrects, not the other way")
	}
	if first := mustReport(t, talimFirst); !mustReport(t, talim).later(first) || first.later(mustReport(t, talim)) {
		t.Fatal("report 55 must supersede report 1")
	}
}

func TestParseEndings(t *testing.T) {
	for _, name := range []string{talimEnd, td2002End} {
		r := mustReport(t, name)
		if !r.ended() || len(r.Fixes) != 1 {
			t.Fatalf("%s: remark %q, %d fixes", name, r.Remark, len(r.Fixes))
		}
	}
}

func TestParseRejects(t *testing.T) {
	good := fixture(t, talim)
	training := bytes.Replace(good, []byte("<Status>通常</Status>"), []byte("<Status>訓練</Status>"), 1)
	if _, err := parseReport(training); err == nil || !strings.Contains(err.Error(), "not a live") {
		t.Fatalf("training product: %v", err)
	}
	noID := bytes.Replace(good, []byte("<EventID>TC1725</EventID>"), []byte("<EventID></EventID>"), 1)
	if _, err := parseReport(noID); err == nil {
		t.Fatal("a report with no EventID parsed")
	}
	if _, err := parseReport([]byte("<html>maintenance</html>")); err == nil {
		t.Fatal("HTML parsed as a report")
	}
	cancel := bytes.Replace(good, []byte("<InfoType>発表</InfoType>"), []byte("<InfoType>取消</InfoType>"), 1)
	if r, err := parseReport(cancel); err != nil || r.InfoType != infoCancel {
		t.Fatalf("cancellation: %+v, %v", r, err)
	}
}

func TestParseFeed(t *testing.T) {
	// Recorded 2026-12-02: 197 entries, warnings and statements, no typhoon.
	got, total, err := parseFeed(fixture(t, recordedFeed))
	if err != nil || len(got) != 0 || total != 197 {
		t.Fatalf("recorded feed: %v, %v", got, err)
	}
	feed := atom("https://www.data.jma.go.jp/developer/xml/data/20261202120000_0_VPTW60_010000.xml",
		"https://www.data.jma.go.jp/developer/xml/data/20261202120000_0_VPWS50_010000.xml",
		"https://www.data.jma.go.jp/developer/xml/data/20261202120000_0_VPTW65_010000.xml")
	got, _, err = parseFeed([]byte(feed))
	if err != nil || len(got) != 2 {
		t.Fatalf("typhoon entries %v, %v", got, err)
	}
	if _, _, err := parseFeed([]byte("not xml")); err == nil {
		t.Fatal("garbage parsed as a feed")
	}
	if _, _, err := parseFeed([]byte("<html><body>maintenance</body></html>")); err == nil {
		t.Fatal("an HTML page parsed as a feed")
	}
}

type multiPolygon struct {
	Type        string           `json:"type"`
	Coordinates [][][][2]float64 `json:"coordinates"`
}

func decodeCone(t *testing.T, raw json.RawMessage) multiPolygon {
	t.Helper()
	var m multiPolygon
	if err := json.Unmarshal(raw, &m); err != nil || m.Type != "MultiPolygon" || len(m.Coordinates) == 0 {
		t.Fatalf("cone %s: %v", raw, err)
	}
	return m
}

// inside is ray casting on a ring.
func inside(ring [][2]float64, lon, lat float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a[1] > lat) != (b[1] > lat) && lon < (b[0]-a[0])*(lat-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

func covered(m multiPolygon, lon, lat float64) bool {
	for _, p := range m.Coordinates {
		if inside(p[0], lon, lat) {
			return true
		}
	}
	return false
}

func TestCone(t *testing.T) {
	r := mustReport(t, talim)
	raw, err := cone(r.Fixes)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeCone(t, raw)
	// One hull per forecast: the 1 h estimate does not shape the cone.
	if len(m.Coordinates) != len(r.Fixes)-2 {
		t.Fatalf("%d hulls for %d fixes", len(m.Coordinates), len(r.Fixes))
	}
	for _, p := range m.Coordinates {
		ring := p[0]
		if ring[0] != ring[len(ring)-1] || signed(ring) <= 0 {
			t.Fatalf("hull not closed counter-clockwise: area %v", signed(ring))
		}
	}
	// Every forecast center is inside; the analysis is the cone's apex.
	for _, f := range r.Fixes[2:] {
		if !covered(m, f.Lon, f.Lat) {
			t.Fatalf("center at %v h (%v, %v) outside the cone", f.Tau, f.Lon, f.Lat)
		}
	}
	// The 120 h circle's edge (650 km is about 5.85° of latitude) is in,
	// beyond it is not.
	last := r.Fixes[len(r.Fixes)-1]
	if !covered(m, last.Lon, last.Lat+5.8) || covered(m, last.Lon, last.Lat+6.0) {
		t.Fatal("the 120 h circle is not 650 km")
	}
	// Same input, same bytes: an unchanged report writes nothing.
	again, _ := cone(r.Fixes)
	if !bytes.Equal(raw, again) {
		t.Fatal("cone not deterministic")
	}
	if g, err := cone(r.Fixes[:1]); g != nil || err != nil {
		t.Fatalf("an analysis alone drew %s, %v", g, err)
	}
}

func signed(ring [][2]float64) float64 {
	var a float64
	for i := 0; i+1 < len(ring); i++ {
		a += ring[i][0]*ring[i+1][1] - ring[i+1][0]*ring[i][1]
	}
	return a / 2
}

// A storm crossing 180°: every part within range, both sides covered.
func TestConeAntimeridian(t *testing.T) {
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	fixes := []fix{
		{Lon: 176, Lat: 20, At: at},
		{Tau: 24, Lon: 179.5, Lat: 22, At: at.Add(24 * time.Hour), Circle: []axis{{Km: 200}}},
		{Tau: 48, Lon: -177, Lat: 25, At: at.Add(48 * time.Hour), Circle: []axis{{Km: 300}}},
	}
	raw, err := cone(fixes)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeCone(t, raw)
	for _, p := range m.Coordinates {
		for _, q := range p[0] {
			if q[0] < -180 || q[0] > 180 {
				t.Fatalf("point %v out of range", q)
			}
		}
	}
	if !covered(m, 179.9, 22) || !covered(m, -177, 25) || covered(m, 0, 22) {
		t.Fatal("cone across 180° is wrong")
	}
}

func TestBuild(t *testing.T) {
	e, err := build(mustReport(t, talim))
	if err != nil {
		t.Fatal(err)
	}
	if e.SourceEventID != "TC1725" || e.Title != "Typhoon Talim (1718)" || e.Kind != domain.KindForecast ||
		e.Type != domain.TypeTropicalCyclone || e.Status != domain.StatusActive {
		t.Fatalf("event %+v", e)
	}
	// 85 kt now, 90 kt forecast (10-minute): 96.8 kt 1-minute, Category 3.
	// Both are JMA's "very strong", so no "forecast" clause.
	if e.Severity != "severe" || e.SourceSeverity != "Very strong typhoon" || e.Attrs["peakWindKt"] != 90.0 {
		t.Fatalf("severity %q / %q", e.Severity, e.SourceSeverity)
	}
	if e.Position == nil || *e.Position != [2]float64{125.5, 25.5} {
		t.Fatalf("pin %v", e.Position)
	}
	if !strings.Contains(e.Summary, "85 kt (157 km/h), 10-minute mean") || !strings.Contains(e.Summary, "moving NNW at 6 kt") ||
		!strings.HasSuffix(e.Summary, "Forecast by the Japan Meteorological Agency.") {
		t.Fatalf("summary %q", e.Summary)
	}
	tr := e.Attrs["forecast"].([]map[string]any)
	if tr[0]["tau"] != 0 || tr[len(tr)-1]["radiusKm"] != 650.0 || tr[len(tr)-1]["stormWarningKm"] != 800.0 || tr[len(tr)-1]["stormType"] != "LOW" {
		t.Fatalf("track ends %v ... %v", tr[0], tr[len(tr)-1])
	}
	if e.Attrs["stormRadiusKm"] != 150.0 || e.Attrs["galeRadiusKm"] != 390.0 || e.Attrs["windAveraging"] != "10-minute" {
		t.Fatalf("attrs %v", e.Attrs)
	}

	d, err := build(mustReport(t, td2001))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Tropical depression, forecast to become a tropical storm" || d.Severity != "minor" {
		t.Fatalf("depression %q %q", d.Title, d.Severity)
	}
	// The final report has no forecast: a point at the last position.
	end, err := build(mustReport(t, talimEnd))
	if err != nil || !strings.Contains(string(end.Geometry), `"Point"`) {
		t.Fatalf("final report geometry %s, %v", end.Geometry, err)
	}
}

func TestSeverityBands(t *testing.T) {
	for _, c := range []struct {
		kt   float64
		want string
	}{
		{30, "minor"}, {59, "minor"}, {60, "moderate"}, {89, "moderate"}, {90, "severe"}, {127, "severe"}, {128, "extreme"},
	} {
		r := &report{EventID: "TC0001", Fixes: []fix{{Lon: 140, Lat: 20, WindKt: c.kt, Class: "TY"}}}
		e, err := build(r)
		if err != nil || e.Severity != c.want {
			t.Errorf("%v kt (10-min) = %q, want %q (%v)", c.kt, e.Severity, c.want, err)
		}
	}
	if math.Abs(105/tenToOneMinute-112.9) > 0.1 {
		t.Fatal("conversion factor changed")
	}
}

// --- Poll against a stub JMA ---

func atom(links ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><feed xmlns="http://www.w3.org/2005/Atom"><title>高頻度（随時）</title>`)
	for _, l := range links {
		fmt.Fprintf(&b, `<entry><title>台風解析・予報情報（５日予報）（Ｈ３０）</title><id>%s</id><updated>2026-12-02T12:00:00Z</updated><link type="application/xml" href="%s"/></entry>`, l, l)
	}
	b.WriteString(`</feed>`)
	return b.String()
}

type stubJMA struct {
	srv   *httptest.Server
	mu    sync.Mutex
	short string
	long  string            // "" serves 500
	files map[string]string // data path -> fixture (or "404")
	raw   map[string][]byte // data path -> body, ahead of files
	hits  map[string]int
}

func newStub(t *testing.T) *stubJMA {
	t.Helper()
	s := &stubJMA{files: map[string]string{}, raw: map[string][]byte{}, hits: map[string]int{}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.hits[r.URL.Path]++
		switch r.URL.Path {
		case "/extra.xml":
			_, _ = w.Write([]byte(s.short))
			return
		case "/extra_l.xml":
			if s.long == "" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(s.long))
			return
		}
		if b, ok := s.raw[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		name, ok := s.files[r.URL.Path]
		if !ok || name == "404" {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// file serves a fixture under a live-style name and returns its link.
func (s *stubJMA) file(slot, stamp, fixture string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := fmt.Sprintf("/data/%s_0_%s_010000.xml", stamp, slot)
	s.files[p] = fixture
	return s.srv.URL + p
}

func (s *stubJMA) set(short, long string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.short, s.long = short, long
}

func (s *stubJMA) hit(link string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, _ := url.Parse(link)
	return s.hits[u.Path]
}

type fakeStore struct {
	mu       sync.Mutex
	active   []string
	upserted [][]domain.Event
	resolved map[string]time.Time
}

func (f *fakeStore) Upsert(_ context.Context, _ string, events []domain.Event) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upserted = append(f.upserted, events)
	for i := range events {
		if id := events[i].SourceEventID; !slices.Contains(f.active, id) {
			f.active = append(f.active, id)
		}
	}
	return len(events), nil
}

func (f *fakeStore) Delete(context.Context, string, []string) (int, error) { return 0, nil }

func (f *fakeStore) ActiveIDs(context.Context, string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.active), nil
}

func (f *fakeStore) Resolve(_ context.Context, _ string, ids []string, at time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.resolved == nil {
		f.resolved = map[string]time.Time{}
	}
	for _, id := range ids {
		f.resolved[id] = at
		f.active = slices.DeleteFunc(f.active, func(s string) bool { return s == id })
	}
	return len(ids), nil
}

func (f *fakeStore) last() map[string]domain.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]domain.Event{}
	if len(f.upserted) > 0 {
		last := f.upserted[len(f.upserted)-1]
		for i := range last {
			out[last[i].SourceEventID] = last[i]
		}
	}
	return out
}

func newSource(t *testing.T, stub *stubJMA, st Store, now *time.Time) *Source {
	t.Helper()
	s := New(fetch.New(fetch.Options{HostGap: time.Millisecond}), st, slog.New(slog.DiscardHandler))
	s.url, s.longURL = stub.srv.URL+"/extra.xml", stub.srv.URL+"/extra_l.xml"
	u, _ := url.Parse(stub.srv.URL)
	s.allowed = func(l *url.URL) bool { return l.Host == u.Host }
	s.now = func() time.Time { return *now }
	return s
}

func TestPollLifecycle(t *testing.T) {
	stub := newStub(t)
	now := time.Date(2017, 9, 13, 13, 0, 0, 0, time.UTC)
	st := &fakeStore{active: []string{"TC1700"}} // stored, no report anywhere: silent
	s := newSource(t, stub, st, &now)
	ctx := context.Background()
	poll := func() {
		t.Helper()
		if _, err := s.Poll(ctx, domain.Validators{}); err != nil {
			t.Fatal(err)
		}
	}

	first := stub.file("VPTW60", "20170908", talimFirst)
	at55 := stub.file("VPTW60", "20170913", talim)
	dep := stub.file("VPTW61", "20170913", td2001)
	stub.set(atom(dep), atom(first, at55))
	poll()
	got := st.last()
	if len(got) != 2 || got["TC1725"].Attrs["serial"] != 55 || got["TC2001"].Title == "" {
		t.Fatalf("first poll stored %v", keys(got))
	}
	if _, ok := st.resolved["TC1700"]; !ok || !st.resolved["TC1700"].Equal(now) {
		t.Fatalf("a storm silent across the long feed was not ended: %v", st.resolved)
	}
	// Files are read once, however often the feeds list them.
	poll()
	for _, l := range []string{first, at55, dep} {
		if n := stub.hit(l); n != 1 {
			t.Fatalf("%s fetched %d times", l, n)
		}
	}
	if stub.hit(s.longURL) != 1 {
		t.Fatal("long feed read again within the hour")
	}

	// A correction replaces the report it corrects.
	fix := stub.file("VPTW61", "20170913b", td2001Fix)
	stub.set(atom(fix), atom(first, at55))
	poll()
	if p := st.last()["TC2001"].Attrs["forecast"].([]map[string]any)[4]["pressureMb"]; p != 986.0 {
		t.Fatalf("correction not applied: pressure %v", p)
	}

	// The dissipation report ends Talim at its own time, after storing it.
	end := stub.file("VPTW60", "20170918", talimEnd)
	stub.set(atom(end), atom(first, at55))
	now = time.Date(2017, 9, 18, 13, 0, 0, 0, time.UTC)
	before := len(st.upserted)
	poll()
	if len(st.upserted) == before || st.last()["TC1725"].Attrs["serial"] != 143 {
		t.Fatal("final report not stored before ending")
	}
	issued := mustReport(t, talimEnd).Issued
	if at, ok := st.resolved["TC1725"]; !ok || !at.Equal(issued) {
		t.Fatalf("Talim ended at %v (%v), want %v", at, ok, issued)
	}
	// Once ended, never written again.
	poll()
	if _, ok := st.last()["TC1725"]; ok {
		t.Fatal("an ended storm was written again")
	}
}

func keys(m map[string]domain.Event) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Without the long feed, silence ends nothing; a file that fails is asked
// for again and blocks endings; a training product is never stored.
func TestPollCautious(t *testing.T) {
	stub := newStub(t)
	now := time.Date(2020, 9, 28, 10, 0, 0, 0, time.UTC)
	st := &fakeStore{active: []string{"TC1700"}}
	s := newSource(t, stub, st, &now)
	ctx := context.Background()

	missing := stub.file("VPTW62", "20200928", "404")
	dep := stub.file("VPTW60", "20200928", td2001)
	stub.set(atom(dep, missing), "") // long feed 500s
	res, err := s.Poll(ctx, domain.Validators{})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.resolved) != 0 {
		t.Fatalf("ended %v without the long feed", st.resolved)
	}
	if res.Validators != (domain.Validators{}) {
		t.Fatal("validators kept while a file is pending")
	}

	stub.set(atom(dep, missing), atom(dep))
	if _, err := s.Poll(ctx, domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if len(st.resolved) != 0 {
		t.Fatalf("ended %v while a file was pending", st.resolved)
	}
	if stub.hit(missing) != 2 {
		t.Fatalf("missing file asked %d times, want again each poll", stub.hit(missing))
	}

	// The file arrives: TC2003 stored, and only now does silence end TC1700.
	stub.mu.Lock()
	stub.files[mustPath(missing)] = td2003
	stub.mu.Unlock()
	now = now.Add(2 * time.Hour) // the long feed is due again
	if _, err := s.Poll(ctx, domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.last()["TC2003"]; !ok {
		t.Fatal("TC2003 not stored once its file came")
	}
	if _, ok := st.resolved["TC1700"]; !ok {
		t.Fatal("silent storm not ended once every file was read")
	}

	training := bytes.Replace(fixture(t, td2003), []byte("<Status>通常</Status>"), []byte("<Status>訓練</Status>"), 1)
	if r, err := parseReport(training); err == nil || r != nil {
		t.Fatal("training product parsed as live")
	}
}

func mustPath(link string) string {
	u, _ := url.Parse(link)
	return u.Path
}

// rawFile serves body under a live-style name and returns its link.
func (s *stubJMA) rawFile(slot, stamp string, body []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := fmt.Sprintf("/data/%s_0_%s_010000.xml", stamp, slot)
	s.raw[p] = body
	return s.srv.URL + p
}

func mustPoll(t *testing.T, s *Source) {
	t.Helper()
	if _, err := s.Poll(context.Background(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
}

// Review finding 1: a storm ended by silence stays ended; the old report
// still in memory never revives it.
func TestSilenceEndedStaysEnded(t *testing.T) {
	stub := newStub(t)
	now := time.Date(2017, 9, 13, 13, 0, 0, 0, time.UTC) // report 1 is from the 8th
	st := &fakeStore{active: []string{"TC1725"}}
	s := newSource(t, stub, st, &now)
	stub.set(atom(), atom(stub.file("VPTW60", "20170908", talimFirst)))
	mustPoll(t, s)
	if _, ok := st.resolved["TC1725"]; !ok {
		t.Fatal("a storm five days silent was not ended")
	}
	for range 3 {
		now = now.Add(time.Minute)
		mustPoll(t, s)
		if _, ok := st.last()["TC1725"]; ok || slices.Contains(st.active, "TC1725") {
			t.Fatal("a storm ended by silence was revived")
		}
	}
}

// Review finding 2: a long-feed file that fails is asked for again on
// later polls, though no feed lists it any more, and blocks endings.
func TestLongFeedFileRetried(t *testing.T) {
	stub := newStub(t)
	now := time.Date(2020, 9, 28, 10, 0, 0, 0, time.UTC)
	st := &fakeStore{active: []string{"TC1700"}}
	s := newSource(t, stub, st, &now)
	link := stub.file("VPTW60", "20200928", "404")
	stub.set(atom(), atom(link))
	mustPoll(t, s)
	now = now.Add(time.Minute)
	mustPoll(t, s) // long feed not due; only the retry asks
	if stub.hit(link) != 2 || len(st.resolved) != 0 {
		t.Fatalf("file asked %d times, ended %v", stub.hit(link), st.resolved)
	}
	stub.mu.Lock()
	stub.files[mustPath(link)] = td2001
	stub.mu.Unlock()
	now = now.Add(time.Minute)
	mustPoll(t, s)
	if _, ok := st.last()["TC2001"]; !ok {
		t.Fatal("retried file not stored")
	}
	if _, ok := st.resolved["TC1700"]; !ok {
		t.Fatal("silent storm not ended once nothing was outstanding")
	}
}

// Review finding 3: a long feed that is an HTML page, or an Atom feed with
// no entries, never ends every stored storm.
func TestWrongLongFeedEndsNothing(t *testing.T) {
	for name, body := range map[string]string{
		"html":  "<html><body>maintenance</body></html>",
		"empty": `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>x</title></feed>`,
	} {
		t.Run(name, func(t *testing.T) {
			stub := newStub(t)
			now := time.Date(2020, 9, 28, 10, 0, 0, 0, time.UTC)
			st := &fakeStore{active: []string{"TC2001", "TC2002"}}
			s := newSource(t, stub, st, &now)
			stub.set(atom(), body)
			mustPoll(t, s)
			if len(st.resolved) != 0 {
				t.Fatalf("ended %v on a %s long feed", st.resolved, name)
			}
		})
	}
}

// Review findings 5 and 7: a failed long feed waits before it is asked
// again, and silence ends nothing on a long reading grown old.
func TestLongFeedBackoffAndTrust(t *testing.T) {
	stub := newStub(t)
	now := time.Date(2020, 9, 28, 10, 0, 0, 0, time.UTC)
	st := &fakeStore{}
	s := newSource(t, stub, st, &now)
	stub.set(atom(), atom(stub.file("VPTW60", "20200928", td2001)))
	mustPoll(t, s) // a good long read; TC2001 stored
	stub.set(atom(), "")
	now = now.Add(time.Hour)
	mustPoll(t, s) // long due, fails
	now = now.Add(time.Minute)
	mustPoll(t, s)
	if n := stub.hit(s.longURL); n != 2 {
		t.Fatalf("long feed asked %d times; a failure must wait", n)
	}
	// Two days on, every long read failing: TC2001 is a day silent, but
	// the last good long reading is too old to trust.
	now = now.Add(48 * time.Hour)
	mustPoll(t, s)
	if len(st.resolved) != 0 {
		t.Fatalf("ended %v on a stale long reading", st.resolved)
	}
}

// Review finding 6: a cancellation withdraws its report, and the storm
// falls back to the one before; of two corrections, the later sent wins.
func TestCancellationAndSecondCorrection(t *testing.T) {
	stub := newStub(t)
	// An hour after report 1, so the fallback is recent enough to show.
	now := mustReport(t, talimFirst).Issued.Add(time.Hour)
	st := &fakeStore{}
	s := newSource(t, stub, st, &now)
	first := stub.file("VPTW60", "20170908", talimFirst)
	at55 := stub.file("VPTW60", "20170913", talim)
	cancel := stub.rawFile("VPTW60", "20170913c", bytes.Replace(fixture(t, talim), []byte("<InfoType>発表</InfoType>"), []byte("<InfoType>取消</InfoType>"), 1))
	stub.set(atom(cancel), atom(first, at55)) // the cancel may be read first
	mustPoll(t, s)
	if got := st.last()["TC1725"].Attrs["serial"]; got != 1 {
		t.Fatalf("serial %v shown after report 55 was canceled", got)
	}

	b := fixture(t, td2001Fix)
	second := bytes.Replace(b, []byte("<DateTime>2020-09-28T06:52:11Z</DateTime>"), []byte("<DateTime>2020-09-28T07:10:00Z</DateTime>"), 1)
	second = bytes.Replace(second, []byte(">986<"), []byte(">990<"), 2)
	if bytes.Equal(second, b) {
		t.Fatal("fixture edit did not apply")
	}
	now = time.Date(2020, 9, 28, 10, 0, 0, 0, time.UTC)
	stub.set(atom(stub.rawFile("VPTW61", "20200928b", second), stub.file("VPTW61", "20200928a", td2001Fix)), atom())
	mustPoll(t, s)
	if p := st.last()["TC2001"].Attrs["forecast"].([]map[string]any)[4]["pressureMb"]; p != 990.0 {
		t.Fatalf("second correction lost: 72 h pressure %v", p)
	}
}

// The manual: a dissipation report may leave out class, center and winds.
// It still ends the storm, at its own time.
func TestDissipationWithoutCenter(t *testing.T) {
	b := fixture(t, talimEnd)
	start := bytes.Index(b, []byte("<Kind>\n"))
	if start < 0 {
		start = bytes.Index(b, []byte("<Kind>"))
	}
	// Keep the first Kind (呼称, with the remark); drop every later one.
	second := bytes.Index(b[start+1:], []byte("<Kind>"))
	end := bytes.LastIndex(b, []byte("</Kind>"))
	if second < 0 || end < 0 {
		t.Fatal("fixture shape changed")
	}
	stripped := append(append([]byte{}, b[:start+1+second]...), b[end+len("</Kind>"):]...)
	r, err := parseReport(stripped)
	if err != nil || !r.ended() || len(r.Fixes) != 0 {
		t.Fatalf("report %+v, %v", r, err)
	}

	stub := newStub(t)
	now := r.Issued.Add(time.Hour)
	st := &fakeStore{active: []string{"TC1725"}}
	s := newSource(t, stub, st, &now)
	stub.set(atom(stub.rawFile("VPTW60", "20170918", stripped)), atom())
	mustPoll(t, s)
	if at, ok := st.resolved["TC1725"]; !ok || !at.Equal(r.Issued) {
		t.Fatalf("ended %v (%v), want at %v", at, ok, r.Issued)
	}
	// Without an ending remark, a report with no center is unreadable.
	noRemark := bytes.Replace(stripped, []byte("台風消滅"), []byte("台風"), 1)
	if _, err := parseReport(noRemark); err == nil {
		t.Fatal("a report with no center and no ending parsed")
	}
}

func TestClassCodes(t *testing.T) {
	for in, want := range map[string]string{
		"台風(TY)": "TY", "台風（STS）": "STS", "熱帯低気圧（TD）": "TD", "温帯低気圧(LOW)": "LOW",
		"ハリケーン（Hurricane）": "Hurricane", "発達した熱帯低気圧（Tropical Storm）": "Tropical Storm", "": "",
	} {
		if got := classCode(in); got != want {
			t.Errorf("classCode(%q) = %q, want %q", in, got, want)
		}
		if want != "" && classNames[want] == "" {
			t.Errorf("no English name for %q", want)
		}
	}
}
