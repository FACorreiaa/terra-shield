package tools

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"shield/internal/agent/llm"
	"shield/internal/aircraft"
	"shield/internal/domain"
)

var now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// stubs answer every repository with fixed rows and remember the last query.
type stubs struct {
	ashOn       bool
	events      []domain.EventRecord
	more        bool
	lastEvents  domain.EventQuery
	deaths      *domain.ConflictDeaths // nil: not loaded
	lastDeaths  *domain.EventQuery     // nil: not asked
	detail      domain.EventDetail
	lastChanges domain.ChangeQuery
	changes     []domain.Change
	fires       []domain.FireDetection
	sites       []domain.HistoricSite
	lastSites   domain.HistoricQuery
	tooLarge    bool
}

func (s *stubs) List(_ context.Context, q domain.EventQuery) ([]domain.EventRecord, bool, error) {
	s.lastEvents = q
	return s.events, s.more, nil
}

func (s *stubs) ConflictDeaths(_ context.Context, q domain.EventQuery) (domain.ConflictDeaths, bool, error) {
	s.lastDeaths = &q
	if s.deaths == nil {
		return domain.ConflictDeaths{}, false, nil
	}
	return *s.deaths, true, nil
}

func (*stubs) FirstSeen(context.Context) (time.Time, error) { return time.Time{}, nil }

func (s *stubs) Detail(_ context.Context, id uuid.UUID) (domain.EventDetail, error) {
	if s.detail.ID != id.String() {
		return domain.EventDetail{}, domain.ErrNotFound
	}
	return s.detail, nil
}

type countriesStub struct{}

func (countriesStub) List(context.Context) ([]domain.CountryStats, error) {
	return []domain.CountryStats{{ISO2: "JP", Name: "Japan", ActiveEvents: 3, MaxSeverity: "severe"}, {ISO2: "FR", Name: "France"}}, nil
}

func (countriesStub) Summary(_ context.Context, iso2 string, _ time.Time) (domain.CountrySummary, error) {
	if iso2 != "JP" {
		return domain.CountrySummary{}, domain.ErrNotFound
	}
	return domain.CountrySummary{
		Country:  domain.CountryStats{ISO2: "JP", Name: "Japan"},
		Counts:   []domain.SeverityCount{{Type: domain.TypeEarthquake, Severity: "severe", Count: 1}, {Type: "flood", Severity: "minor", Count: 2}},
		Coverage: domain.Coverage{OfficialWarnings: true, Sources: []string{"jma"}},
	}, nil
}

type changesStub struct{ s *stubs }

func (c changesStub) List(_ context.Context, q domain.ChangeQuery) ([]domain.Change, error) {
	c.s.lastChanges = q
	return c.s.changes, nil
}

type firesStub struct{ s *stubs }

func (firesStub) Grid(context.Context, domain.FireQuery, float64) ([]domain.FireCell, error) {
	return nil, nil
}

func (f firesStub) Points(_ context.Context, _ domain.FireQuery, limit int) ([]domain.FireDetection, bool, error) {
	return f.s.fires[:min(limit, len(f.s.fires))], len(f.s.fires) > limit, nil
}

type sourcesStub struct{ s *stubs }

func (x sourcesStub) List(context.Context) ([]domain.SourceStatus, error) {
	read := now.Add(-12*time.Hour - 7*time.Minute)
	return []domain.SourceStatus{
		{SourceInfo: domain.SourceInfo{ID: "usgs", Name: "USGS", Attribution: "U.S. Geological Survey", Enabled: true}, LastSuccessAt: &read},
		{SourceInfo: domain.SourceInfo{ID: "ucdp", Enabled: true}},
		{SourceInfo: domain.SourceInfo{ID: "vaac-washington", Enabled: x.s.ashOn}},
		{SourceInfo: domain.SourceInfo{ID: "firms", Enabled: true}},
		{SourceInfo: domain.SourceInfo{ID: "wikidata-bases", Enabled: true}},
		{SourceInfo: domain.SourceInfo{ID: "wikidata-historic", Enabled: true}},
	}, nil
}

type aircraftStub struct{ s *stubs }

func (a aircraftStub) InBox(context.Context, domain.BBox) (aircraft.Result, error) {
	if a.s.tooLarge {
		return aircraft.Result{}, aircraft.ErrTooLarge
	}
	return aircraft.Result{Aircraft: []domain.Aircraft{{Hex: "abc123", Callsign: "TAP123"}}, Complete: true}, nil
}
func (aircraftStub) MaxCells() int { return 4 }

type basesStub struct{}

func (basesStub) InBox(context.Context, *domain.BBox) ([]domain.MilitaryBase, error) { return nil, nil }

type historicStub struct{ s *stubs }

func (historicStub) Grid(context.Context, domain.HistoricQuery, float64) ([]domain.HistoricCell, error) {
	return nil, nil
}

func (h historicStub) Points(_ context.Context, q domain.HistoricQuery, _ int) ([]domain.HistoricSite, bool, error) {
	h.s.lastSites = q
	return h.s.sites, false, nil
}

func newRegistry(t *testing.T, s *stubs) *Registry {
	t.Helper()
	d := Deps{
		Events: s, Countries: countriesStub{}, Changes: changesStub{s}, Fires: firesStub{s}, Sources: sourcesStub{s},
		Aircraft: aircraftStub{s}, Bases: basesStub{}, Historic: historicStub{s}, Now: func() time.Time { return now },
	}
	r, err := NewRegistry(append(DataTools(d), ActionTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func run(t *testing.T, r *Registry, turn *Turn, name, input string) llm.ToolResult {
	t.Helper()
	if turn == nil {
		turn = NewTurn(nil, nil)
	}
	return r.Run(context.Background(), turn, llm.ToolCall{ID: "c1", Name: name, Input: json.RawMessage(input)})
}

// Every tool accepts an input with every property null: the schema's
// property names and the Go structs' JSON names never drift apart.
func TestSchemaMatchesInputs(t *testing.T) {
	r := newRegistry(t, &stubs{})
	for _, spec := range r.Specs() {
		in := map[string]any{}
		for _, p := range spec.Input.Properties {
			in[p.Name] = nil
		}
		b, _ := json.Marshal(in)
		res := run(t, r, nil, spec.Name, string(b))
		if strings.Contains(res.Content, "unknown field") {
			t.Errorf("%s: %s", spec.Name, res.Content)
		}
	}
}

// The neutral schema keeps every provider's rules (ADR 40): every
// property required, no extra properties, no bounds, valid names.
func TestSchemaRules(t *testing.T) {
	r := newRegistry(t, &stubs{})
	want := []string{
		"search_events", "get_event", "list_countries", "country_summary", "what_changed", "heat_detections",
		"aircraft_in_view", "military_bases", "historic_sites", "data_sources",
		"map_fit", "map_fly_to", "filters_set", "layer_set", "event_open", "country_open", "events_highlight",
	}
	if got := strings.Join(r.Names(), ","); got != strings.Join(want, ",") {
		t.Fatalf("tools = %s", got)
	}
	var shared []string
	for _, spec := range r.DataSpecs() {
		shared = append(shared, spec.Name)
	}
	if got := strings.Join(shared, ","); got != "search_events,get_event,list_countries,country_summary,what_changed,heat_detections,military_bases,historic_sites,data_sources" {
		t.Errorf("data tools = %s", got)
	}
	banned := []string{"minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems", "pattern", "format", "default", "oneOf", "allOf"}
	for _, spec := range r.Specs() {
		if spec.Description == "" {
			t.Errorf("%s: no description", spec.Name)
		}
		var walk func(path string, m map[string]any)
		walk = func(path string, m map[string]any) {
			for _, k := range banned {
				if _, ok := m[k]; ok {
					t.Errorf("%s: %q at %s", spec.Name, k, path)
				}
			}
			if alts, ok := m["anyOf"].([]any); ok {
				if len(alts) != 2 || alts[1].(map[string]any)["type"] != "null" {
					t.Errorf("%s: anyOf at %s is not value-or-null", spec.Name, path)
				}
				walk(path, alts[0].(map[string]any))
				return
			}
			if m["type"] == "object" {
				props, _ := m["properties"].(map[string]any)
				req, _ := m["required"].([]string)
				if len(req) != len(props) {
					t.Errorf("%s: %s: required %v, properties %d", spec.Name, path, req, len(props))
				}
				if m["additionalProperties"] != false {
					t.Errorf("%s: %s allows extra properties", spec.Name, path)
				}
				for k, v := range props {
					walk(path+"."+k, v.(map[string]any))
				}
			}
			if items, ok := m["items"].(map[string]any); ok {
				walk(path+"[]", items)
			}
		}
		walk(spec.Name, spec.Input.JSONSchema())
	}
}

// OpenAI's strict function schemas have documented limits (Structured
// Outputs guide, checked 2026-12-10): an object root, at most 5000
// properties and 10 levels of nesting, at most 1000 enum values, and
// 120,000 characters of property names and enum values. Counted over every
// tool together, which is stricter than per schema.
// Gemini takes the plain rendering as parametersJsonSchema. Its function
// names allow letters, digits, underscores and dashes (dots and colons in
// declarations only), up to 128; the schema keywords used must be in the
// subset Google documents.
func TestSchemasFitGemini(t *testing.T) {
	name := regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	allowed := map[string]bool{"type": true, "description": true, "enum": true, "items": true, "properties": true, "required": true, "additionalProperties": true}
	types := map[string]bool{"object": true, "string": true, "integer": true, "number": true, "boolean": true, "array": true}
	var walk func(tool string, m map[string]any)
	walk = func(tool string, m map[string]any) {
		for k := range m {
			if !allowed[k] {
				t.Errorf("%s: keyword %q", tool, k)
			}
		}
		if ty, _ := m["type"].(string); !types[ty] {
			t.Errorf("%s: type %v", tool, m["type"])
		}
		if ps, ok := m["properties"].(map[string]any); ok {
			for _, v := range ps {
				walk(tool, v.(map[string]any))
			}
		}
		if items, ok := m["items"].(map[string]any); ok {
			walk(tool, items)
		}
	}
	specs := newRegistry(t, &stubs{}).Specs()
	for _, spec := range specs {
		if !name.MatchString(spec.Name) {
			t.Errorf("name %q", spec.Name)
		}
		root := spec.Input.Plain()
		if root["type"] != "object" {
			t.Errorf("%s: the root must be an object", spec.Name)
		}
		walk(spec.Name, root)
	}
	if len(specs) == 0 {
		t.Fatal("no tools")
	}
}

func TestSchemasFitOpenAIStrictLimits(t *testing.T) {
	var props, enums, chars, deepest int
	var walk func(m map[string]any, depth int)
	walk = func(m map[string]any, depth int) {
		deepest = max(deepest, depth)
		if alts, ok := m["anyOf"].([]any); ok {
			for _, a := range alts {
				walk(a.(map[string]any), depth)
			}
		}
		if e, ok := m["enum"].([]string); ok {
			enums += len(e)
			for _, v := range e {
				chars += len(v)
			}
		}
		if ps, ok := m["properties"].(map[string]any); ok {
			for k, v := range ps {
				props++
				chars += len(k)
				walk(v.(map[string]any), depth+1)
			}
		}
		if items, ok := m["items"].(map[string]any); ok {
			walk(items, depth+1)
		}
	}
	for _, spec := range newRegistry(t, &stubs{}).Specs() {
		root := spec.Input.JSONSchema()
		if root["type"] != "object" || root["anyOf"] != nil {
			t.Errorf("%s: the root must be a plain object", spec.Name)
		}
		walk(root, 1)
	}
	if props > 5000 || enums > 1000 || chars > 120_000 || deepest > 10 {
		t.Errorf("%d properties, %d enum values, %d characters, %d levels", props, enums, chars, deepest)
	}
	if props == 0 || enums == 0 {
		t.Fatalf("the walk found nothing (%d properties, %d enum values): the schema shape changed", props, enums)
	}
	t.Logf("%d properties, %d enum values, %d characters, %d levels", props, enums, chars, deepest)
}

func TestSearchEventsUsesTheAPIParser(t *testing.T) {
	s := &stubs{events: []domain.EventRecord{{ID: "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11", SourceID: "usgs", Event: domain.Event{Title: "M 6.1", Type: domain.TypeEarthquake}}}}
	r := newRegistry(t, s)
	turn := NewTurn(nil, nil)
	res := run(t, r, turn, "search_events", `{"types":["earthquake"],"severities":null,"categories":null,"kinds":null,"statuses":null,"sources":null,"country":"jp","near":null,"radiusKm":null,"bbox":null,"since":null,"until":null,"limit":5}`)
	if res.IsError {
		t.Fatal(res.Content)
	}
	if s.lastEvents.Country != "JP" || s.lastEvents.Limit != 5 || len(s.lastEvents.Types) != 1 {
		t.Errorf("query = %+v", s.lastEvents)
	}
	if !strings.Contains(res.Content, `"attribution":"U.S. Geological Survey"`) {
		t.Errorf("no credit: %s", res.Content)
	}

	// No types: hazards only, never the opt-in conflict type.
	run(t, r, turn, "search_events", `{}`)
	for _, typ := range s.lastEvents.Types {
		if typ == domain.TypeConflict {
			t.Error("conflicts searched without being asked")
		}
	}

	for name, in := range map[string]string{
		"limit":    `{"limit":51}`,
		"radius":   `{"radiusKm":50}`,
		"bbox":     `{"bbox":[1,2,3]}`,
		"severity": `{"severities":["huge"]}`,
		"near":     `{"near":[200,0]}`,
		"since":    `{"since":"yesterday"}`,
	} {
		if res := run(t, r, turn, "search_events", in); !res.IsError {
			t.Errorf("%s: accepted %s", name, in)
		}
	}
	// Strict mode is the model's promise, not ours: a reply cut mid-call
	// still reaches the tools, and every one answers with an error.
	for _, name := range r.Names() {
		for _, in := range []string{`{"limit":`, `not json`, `[]`} {
			if res := run(t, r, turn, name, in); !res.IsError {
				t.Errorf("%s accepted %s: %s", name, in, res.Content)
			}
		}
	}
}

func TestCitationsArePointedAndReturned(t *testing.T) {
	id := "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"
	other := "7d1c2f9a-1111-4222-8333-944455566677"
	s := &stubs{events: []domain.EventRecord{{ID: id, SourceID: "usgs"}}}
	r := newRegistry(t, s)
	var sent []Action
	turn := NewTurn([]string{"events.highlight", "event.open"}, func(a Action) error { sent = append(sent, a); return nil })
	run(t, r, turn, "search_events", `{}`)
	for _, c := range [][2]string{{"events_highlight", `{"ids":["` + other + `"]}`}, {"event_open", `{"id":"` + other + `"}`}} {
		if res := run(t, r, turn, c[0], c[1]); !res.IsError {
			t.Errorf("%s took an id no tool returned: %s", c[0], res.Content)
		}
	}
	run(t, r, turn, "events_highlight", `{"ids":["`+id+`","`+other+`"]}`)
	if len(sent) != 1 || len(sent[0].Fields["ids"].([]string)) != 1 {
		t.Errorf("the app was sent %+v, want only the returned id", sent)
	}
	got := turn.Citations("")
	if len(got) != 1 || got[0] != id {
		t.Errorf("citations = %v, want only the returned id", got)
	}
}

func TestActionsFollowCapabilities(t *testing.T) {
	r := newRegistry(t, &stubs{})
	var sent []Action
	turn := NewTurn([]string{"map.fit", "layer.set:flights", "events.highlight"}, func(a Action) error {
		sent = append(sent, a)
		return nil
	})
	if res := run(t, r, turn, "map_fit", `{"bbox":[170,-50,-170,-30]}`); res.IsError || !strings.Contains(res.Content, "done") {
		t.Errorf("map_fit across the antimeridian: %s", res.Content)
	}
	if res := run(t, r, turn, "layer_set", `{"layer":"flights","on":true}`); !strings.Contains(res.Content, "done") {
		t.Errorf("layer_set flights: %s", res.Content)
	}
	if res := run(t, r, turn, "layer_set", `{"layer":"bases","on":true}`); !strings.Contains(res.Content, "not available") {
		t.Errorf("layer_set bases without the capability: %s", res.Content)
	}
	if res := run(t, r, turn, "map_fly_to", `{"lon":10,"lat":20,"zoom":null}`); !strings.Contains(res.Content, "not available") {
		t.Errorf("map_fly_to without the capability: %s", res.Content)
	}
	if res := run(t, r, turn, "layer_set", `{"layer":"flights"}`); !res.IsError {
		t.Errorf("layer_set without on was accepted")
	}
	if len(sent) != 2 || sent[0].Type != "map.fit" || sent[1].Type != "layer.set" || sent[1].Fields["on"] != true {
		t.Errorf("sent = %+v", sent)
	}

	// A client that cannot ring events still gets them as citations.
	plain := NewTurn(nil, nil, domain.AgentEvent{ID: "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"})
	if res := run(t, r, plain, "events_highlight", `{"ids":["0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"]}`); !strings.Contains(res.Content, "listed under the answer") {
		t.Errorf("highlight without the capability: %s", res.Content)
	}
}

func TestActionToAGoneClientFailsTheTurn(t *testing.T) {
	r := newRegistry(t, &stubs{})
	gone := errors.New("broken pipe")
	turn := NewTurn([]string{"map.fit"}, func(Action) error { return gone })
	run(t, r, turn, "map_fit", `{"bbox":[0,0,1,1]}`)
	if !errors.Is(turn.Err(), gone) {
		t.Errorf("Err = %v", turn.Err())
	}
}

func TestToolErrors(t *testing.T) {
	s := &stubs{tooLarge: true}
	r := newRegistry(t, s)
	for name, tc := range map[string]struct{ tool, input, want string }{
		"unknown tool":     {"nope", `{}`, "unknown tool"},
		"unknown field":    {"list_countries", `{"x":1}`, "unknown field"},
		"bad event id":     {"get_event", `{"id":"42"}`, "event id"},
		"missing event":    {"get_event", `{"id":"0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"}`, "no event"},
		"unknown country":  {"country_summary", `{"iso2":"ZZ"}`, "unknown country"},
		"bad country":      {"country_summary", `{"iso2":"Japan"}`, "alpha-2"},
		"flights too wide": {"aircraft_in_view", `{"bbox":[-180,-90,180,90]}`, "too large"},
		"since too old":    {"what_changed", `{"since":"2026-11-01T00:00:00Z"}`, "7 days"},
		"hours":            {"heat_detections", `{"bbox":[0,0,1,1],"hours":72}`, "1 to 48"},
	} {
		res := run(t, r, nil, tc.tool, tc.input)
		if !res.IsError || !strings.Contains(res.Content, tc.want) {
			t.Errorf("%s: %s", name, res.Content)
		}
	}
}

func TestResultsFitTheCap(t *testing.T) {
	s := &stubs{}
	for i := 0; i < 50; i++ {
		s.events = append(s.events, domain.EventRecord{ID: uuid.NewString(), SourceID: "usgs", Event: domain.Event{
			Title: strings.Repeat("t", 200), Summary: strings.Repeat("s", 400),
		}})
	}
	r := newRegistry(t, s)
	res := run(t, r, nil, "search_events", `{"limit":50}`)
	if res.IsError || len(res.Content) > MaxResultBytes {
		t.Fatalf("%d bytes, error %v", len(res.Content), res.IsError)
	}
	if !strings.Contains(res.Content, `"truncated":true`) || !strings.Contains(res.Content, `"more":true`) {
		t.Error("cut list not marked")
	}
}

func TestGetEventTrimsLargeAttrs(t *testing.T) {
	id := uuid.New()
	track := make([]any, 40)
	for i := range track {
		track[i] = map[string]any{"lon": 130.0, "lat": 20.0, "at": "2026-12-02T00:00:00Z", "windKt": 80}
	}
	areas := make([]any, 400)
	for i := range areas {
		areas[i] = "Area number " + strings.Repeat("x", 20)
	}
	s := &stubs{detail: domain.EventDetail{EventRecord: domain.EventRecord{ID: id.String(), SourceID: "jma", Event: domain.Event{
		Attrs: map[string]any{"track": track, "areas": areas, "class": "TY"},
	}}}}
	r := newRegistry(t, s)
	res := run(t, r, nil, "get_event", `{"id":"`+id.String()+`"}`)
	if res.IsError {
		t.Fatal(res.Content)
	}
	if !strings.Contains(res.Content, `"attrsOmitted":["areas"]`) || !strings.Contains(res.Content, `"track"`) || !strings.Contains(res.Content, `"class":"TY"`) {
		t.Errorf("trim kept the wrong attrs: %.300s", res.Content)
	}
}

func TestGetEventDropsOldChangesToFit(t *testing.T) {
	s := &stubs{detail: domain.EventDetail{EventRecord: domain.EventRecord{ID: uuid.NewString(), SourceID: "nws"}}}
	for range 5 {
		s.detail.Revisions = append(s.detail.Revisions, domain.Revision{Changes: map[string]any{"summary": strings.Repeat("x", 4000)}})
	}
	res := run(t, newRegistry(t, s), nil, "get_event", `{"id":"`+s.detail.ID+`"}`)
	if n := strings.Count(res.Content, `"changes"`); res.IsError || n < 1 || n > 2 {
		t.Errorf("%d changes, error %v, %d bytes", n, res.IsError, len(res.Content))
	}
}

// "The strongest in the last 24 hours" must not list an older quake that
// is still active, nor rank by Shield's severity (first live eval).
func TestSearchEventsStartedSinceAndSort(t *testing.T) {
	quake := func(id string, age time.Duration, mag float64) domain.EventRecord {
		at := now.Add(-age)
		return domain.EventRecord{ID: id, SourceID: "usgs", Event: domain.Event{
			Type: "earthquake", StartedAt: &at, Attrs: map[string]any{"mag": mag},
		}}
	}
	s := &stubs{events: []domain.EventRecord{
		quake("old-strong", 33*time.Hour, 6.1),
		quake("fresh-weak", time.Hour, 4.8),
		quake("fresh-strong", 16*time.Hour, 5.4),
		quake("fresh-mid", 20*time.Hour, 5.2),
	}}
	r := newRegistry(t, s)
	ids := func(input string) (got []string, more bool) {
		t.Helper()
		res := run(t, r, nil, "search_events", input)
		if res.IsError {
			t.Fatal(res.Content)
		}
		var out struct {
			Events []struct {
				ID string `json:"id"`
			} `json:"events"`
			More bool `json:"more"`
		}
		if err := json.Unmarshal([]byte(res.Content), &out); err != nil {
			t.Fatal(err)
		}
		for _, e := range out.Events {
			got = append(got, e.ID)
		}
		return got, out.More
	}
	since := now.Add(-24 * time.Hour).Format(time.RFC3339)

	got, more := ids(`{"types":["earthquake"],"startedSince":"` + since + `","sort":"magnitude","limit":2}`)
	if strings.Join(got, " ") != "fresh-strong fresh-mid" || !more {
		t.Errorf("strongest = %v, more %v", got, more)
	}
	if s.lastEvents.Limit != scanEvents {
		t.Errorf("read %d events: picking needs them all", s.lastEvents.Limit)
	}
	if got, _ = ids(`{"sort":"newest"}`); strings.Join(got, " ") != "fresh-weak fresh-strong fresh-mid old-strong" {
		t.Errorf("newest = %v", got)
	}
	if ids(`{"limit":5}`); s.lastEvents.Limit != 5 {
		t.Errorf("a plain search read %d events", s.lastEvents.Limit)
	}
	for _, bad := range []string{`{"startedSince":"yesterday"}`, `{"sort":"loudest"}`} {
		if res := run(t, r, nil, "search_events", bad); !res.IsError {
			t.Errorf("%s accepted", bad)
		}
	}
}

// The model quotes these totals instead of counting lists, which it got
// wrong in the first live eval.
func TestTotalsAreGiven(t *testing.T) {
	r := newRegistry(t, &stubs{fires: []domain.FireDetection{{ISO2: "AO"}, {ISO2: "ZM"}, {ISO2: "AO"}}})
	if res := run(t, r, nil, "country_summary", `{"iso2":"JP"}`); !strings.Contains(res.Content, `"activeTotal":3`) {
		t.Errorf("country_summary: %.300s", res.Content)
	}
	res := run(t, r, nil, "heat_detections", `{"bbox":[11,-19,25,-4],"hours":null}`)
	if !strings.Contains(res.Content, `"count":3`) || !strings.Contains(res.Content, `"countByCountry":{"AO":2,"ZM":1}`) {
		t.Errorf("heat_detections: %.300s", res.Content)
	}
}

// "Is there volcanic ash?" was answered "No" while its source was off.
func TestNoSourceIsNotNoEvents(t *testing.T) {
	for _, c := range []struct {
		input string
		ashOn bool
		want  bool
	}{
		{`{"types":["volcanic_ash"]}`, false, true},
		{`{"categories":["ash"]}`, false, true},
		{`{"types":["volcanic_ash"]}`, true, false},
		{`{"types":["conflict"]}`, false, false},
		{`{}`, false, false},
	} {
		res := run(t, newRegistry(t, &stubs{ashOn: c.ashOn}), nil, "search_events", c.input)
		if res.IsError || strings.Contains(res.Content, `"notCovered":"Shield has no source switched on for volcanic_ash`) != c.want {
			t.Errorf("%s with ash on=%v: %s", c.input, c.ashOn, res.Content)
		}
	}
}

// A source that is on but has never loaded is not "nothing there" either:
// conflicts (ucdp in the stub has no success) and the layer tools say so.
func TestNeverLoadedIsNotNothing(t *testing.T) {
	r := newRegistry(t, &stubs{})
	if res := run(t, r, nil, "search_events", `{"types":["conflict"]}`); !strings.Contains(res.Content, `"notCovered":"Shield's source for conflict has not loaded yet`) {
		t.Errorf("search_events: %s", res.Content)
	}
	if res := run(t, r, nil, "search_events", `{"types":["earthquake"]}`); strings.Contains(res.Content, "notCovered") {
		t.Errorf("earthquakes have several sources: %s", res.Content)
	}
	for _, c := range []struct{ tool, input, want string }{
		{"heat_detections", `{"bbox":[11,-19,25,-4],"hours":null}`, `"notLoaded":"Shield's satellite heat detections have not loaded yet`},
		{"military_bases", `{"bbox":[-10,36,-5,43]}`, `"notLoaded":"Shield's military bases have not loaded yet`},
		{"historic_sites", `{"bbox":[-10,36,-5,43]}`, `"notLoaded":"Shield's historic sites have not loaded yet`},
	} {
		if res := run(t, r, nil, c.tool, c.input); !strings.Contains(res.Content, c.want) {
			t.Errorf("%s: %s", c.tool, res.Content)
		}
	}
}

// Over Ukraine the listed events held 1,150 deaths and the map's key gave
// 15,506 more with no exact place: Ask read only the first (ADR 46).
func TestConflictDeathTotals(t *testing.T) {
	ukraine := &domain.ConflictDeaths{Placed: 1150, Unplaced: []domain.CountryDeathTotal{
		{ISO2: "UA", Deaths: 15_506, Forces: "Russia", ForcesDeaths: 15_506}, {ISO2: "ML", Deaths: 544, Forces: "Niger", ForcesDeaths: 300}, {ISO2: "SD", Deaths: 28},
	}}
	// Rounded as the key rounds: given 1150, the model wrote "about 1,150"
	// beside the key's "About 1,200".
	const totals = `"conflictDeaths":{"atMappedPlaces":"about 1,200","noExactPlace":"about 16,100","noExactPlaceByCountry":[` +
		`{"iso2":"UA","deaths":"about 15,500","whose":"all documented losses of Russia's forces"},` +
		`{"iso2":"ML","deaths":"about 540","whose":"mostly documented losses of Niger's forces"},` +
		`{"iso2":"SD","deaths":"about 28"}],"note":"`

	for _, input := range []string{
		`{"types":["conflict"]}`,
		`{"categories":["conflicts"],"country":"UA"}`,
		`{"types":["conflict"],"bbox":[22,44,41,53],"kinds":["observed"]}`,
		`{"types":["conflict"],"sort":"newest","limit":1}`, // an order hides nothing
	} {
		s := &stubs{deaths: ukraine}
		res := run(t, newRegistry(t, s), nil, "search_events", input)
		if res.IsError || !strings.Contains(res.Content, totals) || strings.Contains(res.Content, "deathTotals") {
			t.Errorf("%s: %s", input, res.Content)
		}
		// Known only by country, with no event listed: UCDP still gets its credit.
		if !strings.Contains(res.Content, `"credits":[{"source":"ucdp"`) {
			t.Errorf("%s has no credit: %s", input, res.Content)
		}
	}

	s := &stubs{deaths: ukraine}
	run(t, newRegistry(t, s), nil, "search_events", `{"types":["conflict"],"country":"UA","bbox":[22,44,41,53]}`)
	if s.lastDeaths == nil || s.lastDeaths.Country != "UA" || s.lastDeaths.BBox == nil {
		t.Errorf("deaths asked for %+v", s.lastDeaths)
	}
}

// Deaths with no exact place cannot be filtered, so a filtered search has
// no totals. It says so: the model would add up the events it was given.
func TestFilteredConflictsHaveNoDeathTotals(t *testing.T) {
	loaded := &domain.ConflictDeaths{Placed: 1150}
	for _, input := range []string{
		`{"types":["conflict"],"startedSince":"2026-12-01T00:00:00Z"}`,
		`{"types":["conflict"],"since":"2026-12-01T00:00:00Z"}`,
		`{"types":["conflict"],"near":[37.6,48.5]}`,
		`{"types":["conflict"],"severities":["extreme"]}`,
		`{"types":["conflict"],"statuses":["active","resolved"]}`,
		`{"types":["conflict","earthquake"]}`,
	} {
		s := &stubs{deaths: loaded}
		res := run(t, newRegistry(t, s), nil, "search_events", input)
		if res.IsError || strings.Contains(res.Content, "conflictDeaths") || !strings.Contains(res.Content, `"deathTotals":"None for this search`) {
			t.Errorf("%s: %s", input, res.Content)
		}
		if s.lastDeaths != nil {
			t.Errorf("%s asked for totals it cannot use", input)
		}
	}

	// Never loaded: the events alone are not everyone who died.
	res := run(t, newRegistry(t, &stubs{}), nil, "search_events", `{"types":["conflict"]}`)
	if strings.Contains(res.Content, "conflictDeaths") || !strings.Contains(res.Content, `"deathTotals":"Not loaded yet`) {
		t.Errorf("not loaded: %s", res.Content)
	}
	// Hazards have nothing to say about it.
	s := &stubs{deaths: loaded}
	if res := run(t, newRegistry(t, s), nil, "search_events", `{}`); strings.Contains(res.Content, "eath") || s.lastDeaths != nil {
		t.Errorf("hazards: %s", res.Content)
	}
}

func TestAbout(t *testing.T) {
	for n, want := range map[int64]string{
		0: "none", 1: "about 1", 57: "about 57", 544: "about 540", 995: "about 1,000", 1150: "about 1,200", 1249: "about 1,200",
		15_409: "about 15,400", 1_234_567: "about 1,234,600",
	} {
		if got := about(n); got != want {
			t.Errorf("about(%d) = %q, want %q", n, got, want)
		}
	}
}

// A list cut to fit takes nothing off the totals.
func TestDeathTotalsSurviveACutList(t *testing.T) {
	s := &stubs{deaths: &domain.ConflictDeaths{Placed: 1150, Unplaced: []domain.CountryDeathTotal{{ISO2: "UA", Deaths: 15_506}}}}
	for range 50 {
		s.events = append(s.events, domain.EventRecord{ID: uuid.NewString(), SourceID: "ucdp", Event: domain.Event{
			Type: domain.TypeConflict, Title: strings.Repeat("t", 200), Summary: strings.Repeat("s", 400), SourceSeverity: "3 deaths",
		}})
	}
	res := run(t, newRegistry(t, s), nil, "search_events", `{"types":["conflict"],"limit":50}`)
	if res.IsError || len(res.Content) > MaxResultBytes {
		t.Fatalf("%d bytes, error %v", len(res.Content), res.IsError)
	}
	if !strings.Contains(res.Content, `"truncated":true`) || !strings.Contains(res.Content, `"atMappedPlaces":"about 1,200","noExactPlace":"about 15,500"`) {
		t.Errorf("%.300s", res.Content)
	}
}

func TestDataSourcesGiveTheirAge(t *testing.T) {
	if res := run(t, newRegistry(t, &stubs{}), nil, "data_sources", `{}`); !strings.Contains(res.Content, `"lastSuccessAgo":"12h7m"`) {
		t.Errorf("data_sources: %s", res.Content)
	}
}

func TestHeatTotalsAreNotTheListsLength(t *testing.T) {
	s := &stubs{fires: make([]domain.FireDetection, 1234)}
	for i := range s.fires {
		s.fires[i].ISO2 = "AO"
	}
	r := newRegistry(t, s)
	res := run(t, r, nil, "heat_detections", `{"bbox":[11,-19,25,-4]}`)
	if !strings.Contains(res.Content, `"count":1234,"countByCountry":{"AO":1234}`) || strings.Contains(res.Content, "atLeast") || !strings.Contains(res.Content, `"truncated":true`) {
		t.Errorf("%.200s", res.Content)
	}
	s.fires = make([]domain.FireDetection, countDetections+1)
	if res = run(t, r, nil, "heat_detections", `{"bbox":[11,-19,25,-4]}`); !strings.Contains(res.Content, `"count":25000,"atLeast":true`) {
		t.Errorf("%.200s", res.Content)
	}
}

// NWS warnings carry the time they take effect, often tomorrow.
func TestAWarningToComeIsNotTheNewest(t *testing.T) {
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	s := &stubs{events: []domain.EventRecord{
		{ID: "issued-long-ago", Event: domain.Event{StartedAt: at(20 * time.Hour), UpdatedAt: *at(-50 * time.Hour)}},
		{ID: "issued-today", Event: domain.Event{StartedAt: at(20 * time.Hour), UpdatedAt: *at(-3 * time.Hour)}},
		{ID: "issued-long-ago-began-today", Event: domain.Event{StartedAt: at(-2 * time.Hour), UpdatedAt: *at(-70 * time.Hour)}},
		{ID: "quake", Event: domain.Event{StartedAt: at(-time.Minute), UpdatedAt: *at(0)}},
	}}
	r := newRegistry(t, s)
	res := run(t, r, nil, "search_events", `{"sort":"newest","startedSince":"`+now.Add(-24*time.Hour).Format(time.RFC3339)+`"}`)
	a, b, c := strings.Index(res.Content, `"quake"`), strings.Index(res.Content, `"issued-long-ago-began-today"`), strings.Index(res.Content, `"issued-today"`)
	if a < 0 || b < a || c < b || strings.Contains(res.Content, `"issued-long-ago"`) {
		t.Errorf("%s", res.Content)
	}
}

func TestPickingFromACappedReadSaysSo(t *testing.T) {
	s := &stubs{events: []domain.EventRecord{{ID: "a"}}, more: true}
	r := newRegistry(t, s)
	if res := run(t, r, nil, "search_events", `{"sort":"newest"}`); !strings.Contains(res.Content, `"partial":"Only the 1 most severe`) {
		t.Errorf("%s", res.Content)
	}
	if res := run(t, r, nil, "search_events", `{}`); strings.Contains(res.Content, "partial") {
		t.Errorf("a plain search is in the store's order: %s", res.Content)
	}
}

// The live eval's question: the model put a site 80 km from Fuego at 59 km
// when it worked distances out itself.
func TestPlacesNearAPointCarryTheirDistance(t *testing.T) {
	s := &stubs{sites: []domain.HistoricSite{
		{QID: "Q-far", Name: "Holy Spirit Cathedral", Lat: 14.833663, Lon: -91.520289},
		{QID: "Q-out", Name: "Outside the circle", Lat: 15.3, Lon: -89.9}, // in the box, about 140 km away
		{QID: "Q-near", Name: "Antigua Guatemala", Lat: 14.5573, Lon: -90.7339},
	}}
	r := newRegistry(t, s)
	res := run(t, r, nil, "historic_sites", `{"near":[-90.880,14.473],"radiusKm":100}`)
	var out struct {
		Places []struct {
			ID string `json:"wikidata"`
			Km *int   `json:"distanceKm"`
		} `json:"places"`
	}
	if err := json.Unmarshal([]byte(res.Content), &out); err != nil || res.IsError {
		t.Fatalf("%s", res.Content)
	}
	if len(out.Places) != 2 || out.Places[0].ID != "Q-near" || *out.Places[0].Km != 18 || out.Places[1].ID != "Q-far" || *out.Places[1].Km != 80 {
		t.Errorf("%s", res.Content)
	}
	if bb := s.lastSites.BBox; bb == nil || bb.MinLat > 14.473-0.89 || bb.MaxLat < 14.473+0.89 || bb.MinLon > -90.880-0.92 || bb.MaxLon < -90.880+0.92 {
		t.Errorf("the box sent to the store does not hold the circle: %+v", bb)
	}
	if res := run(t, r, nil, "historic_sites", `{"bbox":[-92,13,-89,16]}`); strings.Contains(res.Content, "distanceKm") || strings.Count(res.Content, "wikidata") != 3 {
		t.Errorf("a box query keeps every site and gives no distance: %s", res.Content)
	}
	for _, bad := range []string{`{}`, `{"bbox":[-92,13,-89,16],"near":[-90,14]}`, `{"radiusKm":10}`, `{"near":[-90,14],"radiusKm":0}`, `{"near":[-90,14],"radiusKm":501}`, `{"near":[200,14]}`, `{"near":[1]}`} {
		if res := run(t, r, nil, "military_bases", bad); !res.IsError {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestAreaAtTheEdgesOfTheMap(t *testing.T) {
	a, err := parseArea(nil, []float64{179.9, 0}, nil)
	if err != nil || a.bbox.MinLon <= a.bbox.MaxLon || a.bbox.MinLon > 179.9 || a.bbox.MaxLon < -180 {
		t.Errorf("across the antimeridian: %+v, %v", a.bbox, err)
	}
	r := 200.0
	a, err = parseArea(nil, []float64{10, 89.5}, &r)
	if err != nil || a.bbox.MaxLat != 90 || a.bbox.MinLon != -180 || a.bbox.MaxLon != 180 {
		t.Errorf("at the pole: %+v, %v", a.bbox, err)
	}
	if d := greatCircleKm(-9.14, 38.72, -0.13, 51.51); d < 1580 || d > 1600 { // Lisbon to London
		t.Errorf("Lisbon to London %.0f km", d)
	}
}

func TestConflictEndIsNotOffered(t *testing.T) {
	end := now.Add(-time.Hour)
	rec := domain.EventRecord{ID: "x", Event: domain.Event{Type: domain.TypeConflict, EndedAt: &end}}
	if e := fromRecord(&rec); e.EndedAt != nil {
		t.Error("a conflict's endedAt is when its window ran out, not when the fighting ended")
	}
	rec.Type = "flood"
	if e := fromRecord(&rec); e.EndedAt == nil {
		t.Error("a flood lost its end")
	}
}

func TestGetEventRelatedAreCitable(t *testing.T) {
	id := uuid.New()
	rel := "7d1c2f9a-1111-4222-8333-944455566677"
	s := &stubs{detail: domain.EventDetail{
		EventRecord: domain.EventRecord{ID: id.String(), SourceID: "usgs-volcanoes"},
		Related:     []domain.RelatedEvent{{ID: rel, SourceID: "eonet", Type: "volcano", Kind: "observed", Status: "active", Title: "Kilauea"}},
	}}
	r := newRegistry(t, s)
	turn := NewTurn([]string{"events.highlight"}, func(Action) error { return nil })
	res := run(t, r, turn, "get_event", `{"id":"`+id.String()+`"}`)
	if res.IsError || !strings.Contains(res.Content, `"related":[{"id":"`+rel+`","source":"eonet"`) {
		t.Fatalf("related missing: %s", res.Content)
	}
	if got := turn.Citations(""); len(got) != 1 || got[0] != id.String() {
		t.Errorf("citations = %v: a related event is citable, not cited until pointed at", got)
	}
	run(t, r, turn, "events_highlight", `{"ids":["`+rel+`"]}`)
	if got := turn.Citations(""); len(got) != 2 {
		t.Errorf("citations = %v: a highlighted related event is cited", got)
	}
}

func TestWhatChangedDefaults(t *testing.T) {
	s := &stubs{}
	r := newRegistry(t, s)
	if res := run(t, r, nil, "what_changed", `{}`); res.IsError {
		t.Fatal(res.Content)
	}
	if !s.lastChanges.Since.Equal(now.Add(-24 * time.Hour)) {
		t.Errorf("since = %v", s.lastChanges.Since)
	}
}
