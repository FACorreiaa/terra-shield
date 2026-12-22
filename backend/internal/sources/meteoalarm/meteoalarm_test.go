package meteoalarm

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"shield/internal/domain"
	"shield/internal/fetch"
	"shield/internal/ingest"
)

// recordedAt is when testdata/feeds-germany.json was fetched; its warnings
// date from 2026-11-10 to 2026-11-20, so some have expired.
var recordedAt = time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestParseRecordedFeed runs over 8 DWD warnings cut from the real German
// feed (English and German blocks kept): one per awareness type, plus the
// red and orange ones.
func TestParseRecordedFeed(t *testing.T) {
	feed, err := Parse(read(t, "feeds-germany.json"), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	warnings := feed.Warnings
	if len(warnings) != 8 {
		t.Fatalf("%d warnings, want 8", len(warnings))
	}
	byType := map[domain.EventType]int{}
	for i := range warnings {
		w := &warnings[i]
		byType[w.Type]++
		if w.Kind != domain.KindWarning || w.Title == "" || len(w.Areas) == 0 || w.Geometry != nil ||
			w.Attrs["language"] != "en" || w.URL != "https://dwd.de/warnungen" {
			t.Fatalf("incomplete %+v", w.Event)
		}
		if (w.Status == domain.StatusResolved) != (w.EndedAt != nil && !w.EndedAt.After(recordedAt)) {
			t.Fatalf("%s status %s ended %v", w.SourceEventID, w.Status, w.EndedAt)
		}
		if sender, _ := w.Attrs["sender"].(string); !strings.Contains(sender, "Deutscher Wetterdienst") && !strings.HasPrefix(sender, "DWD") {
			t.Fatalf("sender %v", w.Attrs["sender"])
		}
	}
	for _, typ := range []domain.EventType{domain.TypeHeavyRain, domain.TypeStorm, domain.TypeSnowIce, domain.TypeCold, domain.TypeWind, domain.TypeOther} {
		if byType[typ] == 0 {
			t.Errorf("no %s warning in %v", typ, byType)
		}
	}

	red := warnings[0]
	if red.Type != domain.TypeHeavyRain || red.Severity != "extreme" || red.SourceSeverity != "Red warning" ||
		red.Title != "Official SEVERE WEATHER WARNING of HEAVY PERSISTENT RAIN · Kreis Rastatt +11" || len(red.Areas) != 12 {
		t.Errorf("red rain %+v areas %d", red.Event, len(red.Areas))
	}
	if warnings[1].Severity != "severe" || len(warnings[1].Supersedes) == 0 {
		t.Errorf("orange update %+v supersedes %v", warnings[1].Event, warnings[1].Supersedes)
	}
}

const edgeCases = `{"warnings": [
 {"alert": {"identifier": "cancel-1", "status": "Actual", "msgType": "Cancel", "sent": "2026-11-16T10:00:00Z",
   "references": "sender,old-1,2026-11-15T10:00:00Z sender,old-2,2026-11-15T11:00:00Z", "info": []}},
 {"alert": {"identifier": "green", "status": "Actual", "msgType": "Alert", "sent": "2026-11-16T10:00:00Z", "info": [
   {"language": "en", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "1; green; Minor"}],
    "area": [{"areaDesc": "A", "geocode": [{"valueName": "EMMA_ID", "value": "PT001"}]}]}]}},
 {"alert": {"identifier": "green-update", "status": "Actual", "msgType": "Update", "sent": "2026-11-16T12:00:00Z",
   "references": "sender,yellow-1,2026-11-16T09:00:00Z", "info": [
   {"language": "en", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "1; green; Minor"}],
    "area": [{"areaDesc": "A", "geocode": [{"valueName": "EMMA_ID", "value": "PT001"}]}]}]}},
 {"alert": {"identifier": "exercise", "status": "Exercise", "msgType": "Alert", "sent": "2026-11-16T10:00:00Z", "info": []}},
 {"alert": {"identifier": "pt-heat", "status": "Actual", "msgType": "Alert", "sent": "2026-11-16T10:00:00Z", "info": [
   {"language": "pt-PT", "event": "Tempo quente", "headline": "", "expires": "2026-11-17T00:00:00Z", "onset": "not a time",
    "description": "Calor.", "instruction": "Beba água.",
    "parameter": [{"valueName": "awareness_level", "value": "3"}, {"valueName": "awareness_type", "value": "5; high-temperature"}],
    "area": [{"areaDesc": "Lisboa", "geocode": [{"valueName": "EMMA_ID", "value": "PT011"}]},
             {"areaDesc": "Lisboa again", "geocode": [{"valueName": "EMMA_ID", "value": "PT011"}]}]}]}},
 {"alert": {"identifier": "no-areas", "status": "Actual", "msgType": "Alert", "sent": "2026-11-16T10:00:00Z", "info": [
   {"language": "en", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "2; yellow; Moderate"}], "area": []}]}},
 {"alert": {"identifier": "odd-type", "status": "Actual", "msgType": "Alert", "sent": "2026-11-16T10:00:00Z", "info": [
   {"language": "en", "event": "Something", "expires": "2026-11-17T00:00:00Z",
    "parameter": [{"valueName": "awareness_level", "value": "2; yellow; Moderate"}, {"valueName": "awareness_type", "value": "99; new"}],
    "area": [{"areaDesc": "B", "geocode": [{"valueName": "EMMA_ID", "value": "ES001"}]}]}]}}
]}`

func TestParseEdgeCases(t *testing.T) {
	feed, err := Parse([]byte(edgeCases), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	warnings, skipped := feed.Warnings, feed.Skipped
	// Every identifier counts as listed, stored or not (green, exercise).
	if !feed.Listed["green"] || !feed.Listed["exercise"] || !feed.Listed["pt-heat"] || feed.Listed["old-1"] {
		t.Errorf("listed %v", feed.Listed)
	}
	// green is dropped by design and uncounted; the exercise is not a warning.
	if len(skipped) != 1 || skipped[SkipNoArea] != 1 {
		t.Errorf("skipped %v, want only no-areas as %s", skipped, SkipNoArea)
	}
	if len(warnings) != 4 {
		t.Fatalf("kept %d, want cancel-1, green-update, pt-heat, odd-type", len(warnings))
	}
	// Lowered to green: nothing to store, but the yellow it replaces goes.
	if g := warnings[1]; !g.Cancel || strings.Join(g.Supersedes, ",") != "yellow-1" {
		t.Errorf("green update %+v", g)
	}
	warnings = append(warnings[:1], warnings[2:]...)
	if c := warnings[0]; !c.Cancel || strings.Join(c.Supersedes, ",") != "old-1,old-2" {
		t.Errorf("cancel %+v", c)
	}
	heat := warnings[1]
	if heat.Type != domain.TypeHeat || heat.Severity != "severe" || heat.SourceSeverity != "Awareness level 3" ||
		heat.Title != "Tempo quente · Lisboa +1" || heat.Summary != "Calor.\n\nBeba água." || heat.URL != "https://meteoalarm.org/" ||
		len(heat.Areas) != 2 || fmt.Sprint(heat.Attrs["emmaIds"]) != "[PT011]" || !heat.StartedAt.Equal(time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("non-English heat %+v areas %v", heat.Event, heat.Areas)
	}
	if odd := warnings[2]; odd.Type != domain.TypeOther || odd.Status != domain.StatusActive {
		t.Errorf("unknown type %+v", odd.Event)
	}
}

func TestCAPAreas(t *testing.T) {
	emma := valuePair{"EMMA_ID", "FR026"}
	nuts := valuePair{"NUTS3", "FR712"}
	cases := []struct {
		name     string
		polygons []string
		geocodes []valuePair
		want     string // polygons as JSON, or codes as type:value
		ok       bool
	}{
		{
			"closed polygon wins over codes",
			[]string{"46.5,6.3 46.6,6.3 46.6,6.4 46.5,6.3"},
			[]valuePair{emma},
			`{"coordinates":[[[6.3,46.5],[6.3,46.6],[6.4,46.6],[6.3,46.5]]],"type":"Polygon"}`, true,
		},
		{
			"open ring closed",
			[]string{"46.5,6.3 46.6,6.3 46.6,6.4"},
			nil,
			`{"coordinates":[[[6.3,46.5],[6.3,46.6],[6.4,46.6],[6.3,46.5]]],"type":"Polygon"}`, true,
		},
		{"EMMA kept alone", nil, []valuePair{nuts, emma}, "EMMA_ID:FR026", true},
		{"alias when no EMMA", nil, []valuePair{nuts, {"NUTS3", " "}}, "NUTS3:FR712", true},
		{"bad polygon falls back to codes", []string{"46.5,6.3 nonsense"}, []valuePair{emma}, "EMMA_ID:FR026", true},
		{"out of range", []string{"95,6.3 46.6,6.3 46.6,6.4 95,6.3"}, nil, "", false},
		{"too few points", []string{"46.5,6.3 46.6,6.3 46.5,6.3"}, nil, "", false},
		{"nothing", nil, nil, "", false},
	}
	for _, c := range cases {
		a, ok := capArea(c.polygons, c.geocodes)
		var got []string
		for _, p := range a.Polygons {
			got = append(got, string(p))
		}
		for _, k := range a.Codes {
			got = append(got, k.Type+":"+k.Value)
		}
		if ok != c.ok || strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v %q, want %v %q", c.name, ok, got, c.ok, c.want)
		}
	}
}

func TestReferences(t *testing.T) {
	got := references("a,id-1,2026 b,id-2,2026 malformed ,,x")
	if strings.Join(got, ",") != "id-1,id-2" {
		t.Fatalf("%v", got)
	}
}

// fakeAreas knows every code except "UNKNOWN".
type fakeAreas struct{}

func (fakeAreas) Resolve(_ context.Context, areas []Area) (json.RawMessage, bool, error) {
	for _, a := range areas {
		for _, c := range a.Codes {
			if c.Value == "UNKNOWN" {
				return nil, false, nil
			}
		}
	}
	return json.RawMessage(`{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}`), true, nil
}

type fakeStore struct {
	upserted []domain.Event
	calls    int // Upsert calls: one per country that answered
	deleted  []string
	order    []string            // "upsert" and "delete", in call order
	active   map[string][]string // country → active ids, for ActiveIDsWithAttr
	resolved []string
}

func (f *fakeStore) Resolve(_ context.Context, _ string, ids []string, _ time.Time) (int, error) {
	f.resolved = append(f.resolved, ids...)
	return len(ids), nil
}

func (*fakeStore) ResolveExpired(context.Context, string, time.Time) (int, error) { return 0, nil }

func (f *fakeStore) ActiveIDsWithAttr(_ context.Context, _, key, value string) ([]string, error) {
	if key != "country" {
		return nil, fmt.Errorf("unexpected attr %q", key)
	}
	return f.active[value], nil
}

func (f *fakeStore) Upsert(_ context.Context, _ string, events []domain.Event) (int, error) {
	f.calls++
	f.order = append(f.order, "upsert")
	f.upserted = append(f.upserted, events...)
	return len(events), nil
}

func (f *fakeStore) Delete(_ context.Context, _ string, ids []string) (int, error) {
	f.order = append(f.order, "delete")
	f.deleted = append(f.deleted, ids...)
	return 0, nil
}

var _ ingest.EventStore = (*fakeStore)(nil)

func newTestSource(t *testing.T, handler http.HandlerFunc, countries ...Country) (*Source, *fakeStore) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	store := &fakeStore{}
	s := New(fetch.New(fetch.Options{HostGap: time.Millisecond}), store, fakeAreas{}, slog.New(slog.DiscardHandler))
	s.base, s.countries = srv.URL+"/feeds-", countries
	s.now = func() time.Time { return recordedAt }
	return s, store
}

func TestPoll(t *testing.T) {
	germany := read(t, "feeds-germany.json")
	unknownArea := strings.Replace(edgeCases, `"PT011"`, `"UNKNOWN"`, 2)
	s, store := newTestSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feeds-germany":
			_, _ = w.Write(germany)
		case "/feeds-portugal":
			_, _ = w.Write([]byte(unknownArea))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}, Country{"DE", "germany"}, Country{"PT", "portugal"}, Country{"FR", "france"})

	res, err := s.Poll(t.Context(), domain.Validators{})
	if err != nil {
		t.Fatalf("one failing country must not fail the poll: %v", err)
	}
	// 8 German + odd-type; the Portuguese heat warning has an unknown area.
	if len(store.upserted) != 9 || res.Upserted != 9 || store.calls != 2 {
		t.Fatalf("upserted %d in %d calls, result %+v", len(store.upserted), store.calls, res)
	}
	// Each country's superseded warnings go right after its own upsert.
	if got := strings.Join(store.order, ","); got != "upsert,delete,upsert,delete" {
		t.Fatalf("store calls %s", got)
	}
	if r := store.upserted[0].CountryRule; r.Issuer != "DE" || r.MinShare != NeighborShare {
		t.Fatalf("country rule %+v", r)
	}
	if store.upserted[0].Attrs["country"] != "DE" || store.upserted[8].Attrs["country"] != "PT" || store.upserted[0].Geometry == nil {
		t.Fatalf("country/geometry %+v", store.upserted[0])
	}
	var canceled int
	for _, id := range store.deleted {
		if id == "old-1" || id == "old-2" {
			canceled++
		}
	}
	if canceled != 2 || len(store.deleted) <= 2 {
		t.Fatalf("deleted %v", store.deleted)
	}
}

func TestPollAllCountriesFail(t *testing.T) {
	s, _ := newTestSource(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}, Country{"DE", "germany"}, Country{"FR", "france"})
	if _, err := s.Poll(t.Context(), domain.Validators{}); err == nil || !strings.Contains(err.Error(), "DE") || !strings.Contains(err.Error(), "FR") {
		t.Fatalf("err %v", err)
	}
}

func TestInfoCoverage(t *testing.T) {
	info := New(nil, nil, nil, nil).Info()
	if !info.OfficialWarnings || len(info.Coverage) != len(Countries) || info.Coverage[0] != "AT" || info.License != "CC BY 4.0" {
		t.Fatalf("%+v", info)
	}
}

// TestWarningTitle covers how members write headlines (2026-11-19 feeds).
func TestWarningTitle(t *testing.T) {
	ro := "Local și temporar vântul va avea intensificări cu viteze la rafală de 50...70 km/h, iar la munte"
	cases := []struct {
		name, headline, event string
		level, typ            int
		areas                 []string
		want                  string
		used                  bool
	}{
		{
			name: "area inside a word is not a match", headline: "Moderate rain-flood warning", level: 2, typ: 12,
			areas: []string{"Calvados", "Ain"}, want: "Moderate rain-flood warning · Calvados +1", used: true,
		},
		{"short headline, place added", "Strong rainfall", "Strong rainfall", 2, 10, []string{"Genève"}, "Strong rainfall · Genève", true},
		{
			"place already named", "Yellow Strong wind warning for Poland - Opolskie Province Nyski County", "Yellow Wind warning", 2, 1,
			[]string{"Opolskie Province Nyski County"},
			"Yellow Wind warning · Opolskie Province Nyski County", false,
		},
		{
			"sentence headline, event name", "Gale, yellow level, North Cape - Slettnes lighthouse, 2026-11-14T12:00:00+00:00, 2026-11-15", "Gale", 2, 1,
			[]string{"North Cape - Slettnes lighthouse"},
			"Gale · North Cape - Slettnes lighthouse", false,
		},
		{"Romanian headline, junk event", ro, "awareness_type=1, awareness_level=2", 2, 1, []string{"Alba", "Arad", "Argeș"}, "Yellow wind warning · Alba +2", false},
		{
			"long area cut", "Status Yellow - Marine Gale warning from Wicklow Head to Valentia to Fair Head, on the Irish Sea", "Yellow Gale", 2, 1,
			[]string{"From Wicklow Head to Valentia to Fair Head, on the Irish Sea South of Anglesey"},
			"Yellow Gale · From Wicklow Head to Valentia to Fair…", false,
		},
		{"no areas", "Snowfall", "", 3, 2, nil, "Snowfall", true},
		{"unknown type", "", "", 4, 99, []string{"X"}, "Red weather warning · X", false},
	}
	for _, c := range cases {
		got, used := warningTitle(c.headline, c.event, c.level, c.typ, c.areas)
		if got != c.want || used != c.used {
			t.Errorf("%s: %q used=%v, want %q used=%v", c.name, got, used, c.want, c.used)
		}
	}
}

// TestPollReconcilesSnapshot: an active warning the country's feed no
// longer lists is removed; a replaced one the feed still lists is not
// stored again; an empty feed removes nothing.
func TestPollReconcilesSnapshot(t *testing.T) {
	replacedStillListed := `{"warnings": [
 {"alert": {"identifier": "old-yellow", "status": "Actual", "msgType": "Alert", "sent": "2026-11-16T09:00:00Z", "info": [
   {"language": "en", "headline": "Wind", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "2; yellow; Moderate"}],
    "area": [{"areaDesc": "A", "geocode": [{"valueName": "EMMA_ID", "value": "PT001"}]}]}]}},
 {"alert": {"identifier": "new-orange", "status": "Actual", "msgType": "Update", "sent": "2026-11-16T10:00:00Z",
   "references": "sender,old-yellow,2026-11-16T09:00:00Z", "info": [
   {"language": "en", "headline": "Wind", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "3; orange; Severe"}],
    "area": [{"areaDesc": "A", "geocode": [{"valueName": "EMMA_ID", "value": "PT001"}]}]}]}}
]}`
	s, store := newTestSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feeds-portugal":
			_, _ = w.Write([]byte(replacedStillListed))
		case "/feeds-spain":
			_, _ = w.Write([]byte(`{"warnings": []}`))
		}
	}, Country{"PT", "portugal"}, Country{"ES", "spain"})
	store.active = map[string][]string{
		"PT": {"new-orange", "old-yellow", "vanished"},
		"ES": {"es-1"},
	}
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if len(store.upserted) != 1 || store.upserted[0].SourceEventID != "new-orange" {
		t.Fatalf("upserted %v, want only new-orange", store.upserted)
	}
	if got := fmt.Sprint(store.upserted[0].Supersedes); got != "[old-yellow]" {
		t.Fatalf("new-orange supersedes %s, want [old-yellow]", got)
	}
	// Replaced: deleted, the new version carries it on. Vanished: resolved,
	// kept in history. The empty ES feed touches nothing.
	if got := fmt.Sprint(store.deleted); got != "[old-yellow]" {
		t.Fatalf("deleted %s, want only the replaced PT warning", got)
	}
	if got := fmt.Sprint(store.resolved); got != "[vanished]" {
		t.Fatalf("resolved %s, want only the vanished PT warning", got)
	}
}

// v2 and v3 both listed, v3 naming only v2: v3 replaces the stored v1
// too, so it carries on v1's history.
func TestPollFollowsSupersededChain(t *testing.T) {
	alert := func(id, msgType, refs, level string) string {
		r := ""
		if refs != "" {
			r = `"references": "` + refs + `",`
		}
		return `{"alert": {"identifier": "` + id + `", "status": "Actual", "msgType": "` + msgType + `", "sent": "2026-11-16T10:00:00Z", ` + r + ` "info": [
   {"language": "en", "headline": "Wind", "expires": "2026-11-17T00:00:00Z", "parameter": [{"valueName": "awareness_level", "value": "` + level + `"}],
    "area": [{"areaDesc": "A", "geocode": [{"valueName": "EMMA_ID", "value": "PT001"}]}]}]}}`
	}
	feed := `{"warnings": [` +
		alert("v2", "Update", "sender,v1,2026-11-16T09:00:00Z", "3; orange; Severe") + `,` +
		alert("v3", "Update", "sender,v2,2026-11-16T10:00:00Z", "3; orange; Severe") + `]}`
	s, store := newTestSource(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(feed))
	}, Country{"PT", "portugal"})
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if len(store.upserted) != 1 || store.upserted[0].SourceEventID != "v3" {
		t.Fatalf("upserted %v, want only v3", store.upserted)
	}
	if got := fmt.Sprint(store.upserted[0].Supersedes); got != "[v2 v1]" {
		t.Fatalf("v3 supersedes %s, want [v2 v1]", got)
	}
}

func TestSupersededBy(t *testing.T) {
	refs := map[string][]string{"c": {"b"}, "b": {"a"}, "a": {"c"}} // a cycle ends
	if got := fmt.Sprint(supersededBy([]string{"b"}, refs)); got != "[b a c]" {
		t.Fatalf("got %s", got)
	}
	if supersededBy(nil, refs) != nil {
		t.Fatal("nothing replaced")
	}
}

// rwsAlert is one record as Rijkswaterstaat issues it: valid for 17
// minutes, sent again every 10 under a new id, naming no earlier one. The
// shape is from the Dutch feed of 2026-12-22, where every record was green;
// the yellow and orange levels are ours.
func rwsAlert(sent time.Time, area, level string) string {
	return fmt.Sprintf(`{"alert": {"identifier": "2.49.0.0.528.0.NL.%s.%s", "status": "Actual", "msgType": "Alert", "sent": %q, "info": [
   {"language": "nl-NL", "headline": "Flooding", "onset": %q, "expires": %q,
    "parameter": [{"valueName": "awareness_level", "value": %q}, {"valueName": "awareness_type", "value": "12; flooding"}],
    "area": [{"areaDesc": "Zeeland", "geocode": [{"valueName": "EMMA_ID", "value": "NL010"}]}]}]}}`,
		sent.Format("060102150405"), area, sent.Format(time.RFC3339), sent.Format(time.RFC3339), sent.Add(17*time.Minute).Format(time.RFC3339), level)
}

// The Dutch feed was 39 MB on 2026-12-22, over fetch's default cap, so
// every poll of it failed. Fetched here with the options production uses.
func TestPollLargeFeed(t *testing.T) {
	const size = 40 << 20
	var b strings.Builder
	b.WriteString(`{"warnings": [`)
	for sent := recordedAt.Add(-120 * time.Hour); b.Len() < size; sent = sent.Add(time.Second) {
		b.WriteString(rwsAlert(sent, "FL_ZE", "1; green; Minor") + ",")
	}
	b.WriteString(rwsAlert(recordedAt, "CO_ZE", "2; yellow; Moderate") + `]}`)
	s, store := newTestSource(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(b.String()))
	}, Country{"NL", "netherlands"})
	o := FetchOptions("test")
	o.HostGap = time.Millisecond
	s.client = fetch.New(o)
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	if len(store.upserted) != 1 {
		t.Fatalf("stored %d, want the one yellow warning", len(store.upserted))
	}
}

// A warning sent again and again under new ids is one event, under its
// first id, with the latest record's level and end. After a gap it is a
// new event; another area's is always its own.
func TestParseFoldsReissues(t *testing.T) {
	const yellow, orange = "2; yellow; Moderate", "3; orange; Severe"
	first := recordedAt.Add(-3 * time.Hour)
	again := recordedAt.Add(-20 * time.Minute) // over an hour after the first ones ended
	at := func(d time.Duration, area, level string) string { return rwsAlert(first.Add(d), area, level) }
	feed := `{"warnings": [` + strings.Join([]string{
		at(20*time.Minute, "FL_ZE", orange), // feed order is not time order
		at(0, "FL_ZE", yellow),
		at(10*time.Minute, "FL_ZE", yellow),
		at(30*time.Minute, "FL_ZE", "1; green; Minor"),
		at(5*time.Minute, "FL_ZH", yellow),
		rwsAlert(again, "FL_ZE", yellow),
		rwsAlert(again.Add(10*time.Minute), "FL_ZE", yellow),
	}, ",") + `]}`
	p, err := Parse([]byte(feed), recordedAt)
	if err != nil {
		t.Fatal(err)
	}
	id := func(t time.Time, area string) string {
		return "2.49.0.0.528.0.NL." + t.Format("060102150405") + "." + area
	}
	got := map[string]domain.Event{}
	for i := range p.Warnings {
		got[p.Warnings[i].SourceEventID] = p.Warnings[i].Event
	}
	if len(p.Warnings) != 3 || len(got) != 3 {
		t.Fatalf("%d warnings %v, want 3", len(p.Warnings), slices.Collect(maps.Keys(got)))
	}
	old := got[id(first, "FL_ZE")]
	if old.Severity != "severe" || old.Status != domain.StatusResolved || old.StartedAt == nil || !old.StartedAt.Equal(first) ||
		old.EndedAt == nil || !old.EndedAt.Equal(first.Add(37*time.Minute)) {
		t.Errorf("first run of the warning %+v", old)
	}
	if _, ok := got[id(first.Add(5*time.Minute), "FL_ZH")]; !ok {
		t.Error("the other area's warning was folded away")
	}
	if e := got[id(again, "FL_ZE")]; e.Status != domain.StatusActive || !e.StartedAt.Equal(again) {
		t.Errorf("second run of the warning %+v", e)
	}
}

// The Dutch feed is read every 30 minutes while all of it is green, and at
// every poll while a warning is active: Rijkswaterstaat's last 17 minutes,
// so a slower pace would end and restart one in force. Other countries,
// and a failed read, never wait.
func TestPollSlowsQuietDutchFeed(t *testing.T) {
	const green, yellow = "1; green; Minor", "2; yellow; Moderate"
	now, level, fail := recordedAt, green, false
	reads := map[string]int{}
	s, store := newTestSource(t, func(w http.ResponseWriter, r *http.Request) {
		reads[r.URL.Path]++
		if r.URL.Path == "/feeds-netherlands" {
			if fail {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"warnings": [` + rwsAlert(now, "FL_ZE", level) + `]}`))
			return
		}
		_, _ = w.Write([]byte(`{"warnings": []}`))
	}, Country{"NL", "netherlands"}, Country{"BE", "belgium"})
	s.now = func() time.Time { return now }

	steps := []struct {
		after time.Duration // since the previous poll; the schedule drifts by seconds
		level string
		fail  bool
		read  bool
	}{
		{0, green, false, true}, // the first poll after a start always reads
		{10 * time.Minute, green, false, false},
		{10*time.Minute - 7*time.Second, yellow, false, false},
		{10*time.Minute - 7*time.Second, yellow, false, true}, // 30 minutes, less the drift
		{10 * time.Minute, yellow, false, true},
		{10 * time.Minute, green, false, true},
		{10 * time.Minute, green, false, false},
		{10 * time.Minute, green, false, false},
		{10 * time.Minute, green, true, true},
		{10 * time.Minute, green, false, true}, // the failed read is tried again at once
		{10 * time.Minute, green, false, false},
	}
	for i, st := range steps {
		now, level, fail = now.Add(st.after), st.level, st.fail
		before := reads["/feeds-netherlands"]
		if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
		if got := reads["/feeds-netherlands"] > before; got != st.read {
			t.Errorf("poll %d: Dutch feed read %v, want %v", i, got, st.read)
		}
	}
	if reads["/feeds-belgium"] != len(steps) {
		t.Errorf("Belgium read %d times, want every poll (%d)", reads["/feeds-belgium"], len(steps))
	}
	if len(store.upserted) != 2 {
		t.Errorf("stored %d, want the yellow of both polls that saw it", len(store.upserted))
	}
}

// Every country read failed while another waited its turn: still a failure.
func TestPollFailsWhenEveryReadFails(t *testing.T) {
	fail := false
	s, _ := newTestSource(t, func(w http.ResponseWriter, _ *http.Request) {
		if fail {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"warnings": []}`))
	}, Country{"NL", "netherlands"}, Country{"BE", "belgium"})
	if _, err := s.Poll(t.Context(), domain.Validators{}); err != nil {
		t.Fatal(err)
	}
	fail = true
	if _, err := s.Poll(t.Context(), domain.Validators{}); err == nil || !strings.Contains(err.Error(), "BE") {
		t.Fatalf("err %v, want Belgium's failure", err)
	}
}
