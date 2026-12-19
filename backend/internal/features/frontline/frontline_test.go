package frontline

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"shield/internal/config"
	"shield/internal/domain"
	"shield/internal/server"
)

type fakeRepo struct{ fl *domain.FrontLine }

func (f fakeRepo) Latest(context.Context) (*domain.FrontLine, bool, error) {
	return f.fl, f.fl != nil, nil
}

func (f fakeRepo) ShapesByHash(_ context.Context, h string) ([]byte, bool, error) {
	if f.fl == nil || h != f.fl.ShapesHash {
		return nil, false, nil
	}
	return []byte(`{"type":"FeatureCollection","features":[]}`), true, nil
}

func get(t *testing.T, f *Feature, target, etag string) *httptest.ResponseRecorder {
	t.Helper()
	d := &server.Deps{Config: config.Base{}, Logger: slog.New(slog.DiscardHandler), Health: server.NewHealth()}
	srv, err := server.New(d, []server.Feature{f})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, r)
	return w
}

var hash = strings.Repeat("ab", 32)

func stored() *domain.FrontLine {
	return &domain.FrontLine{
		FrontLineState: domain.FrontLineState{Newest: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
		Version:        "20261218053606977543",
		Days:           json.RawMessage(`[{"date":"2026-12-18","toRussia":[1],"toUkraine":[],"areaKm2":{"toRussia":10,"toUkraine":0}}]`),
		Holds:          json.RawMessage(`{"1":"R"}`),
		ShapesHash:     hash,
		UpdatedAt:      time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC),
	}
}

func TestGet(t *testing.T) {
	w := get(t, New(fakeRepo{stored()}, true), "/v1/front-line", "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
	var got struct {
		Version     string            `json:"version"`
		NewestDate  string            `json:"newestDate"`
		Shapes      string            `json:"shapes"`
		Basis       string            `json:"basis"`
		Attribution map[string]string `json:"attribution"`
		Days        []map[string]any  `json:"days"`
		Holds       map[string]string `json:"holds"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.NewestDate != "2026-12-18" || got.Shapes != "/v1/front-line/shapes/"+hash+".geojson" || got.Holds["1"] != "R" ||
		len(got.Days) != 1 || !strings.Contains(got.Attribution["notice"], "ODbL") || got.Attribution["namesCredit"] == "" ||
		!strings.Contains(got.Basis, "DeepStateMap and UAControlMap") {
		t.Errorf("%+v", got)
	}
	if again := get(t, New(fakeRepo{stored()}, true), "/v1/front-line", w.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Errorf("revalidation: %d", again.Code)
	}
}

func TestOffOrEmptyIsNotFound(t *testing.T) {
	for _, c := range []struct {
		name string
		f    *Feature
	}{{"off", New(fakeRepo{stored()}, false)}, {"not loaded", New(fakeRepo{}, true)}} {
		for _, p := range []string{"/v1/front-line", "/v1/front-line/shapes/" + hash + ".geojson"} {
			// Before a first load no hash exists, so a shapes URL is simply not found.
			want := `"code":"front_line_unavailable"`
			if c.name == "not loaded" && strings.Contains(p, "shapes") {
				want = `"code":"not_found"`
			}
			if w := get(t, c.f, p, ""); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s %s: %d %s", c.name, p, w.Code, w.Body)
			}
		}
	}
}

func TestShapes(t *testing.T) {
	f := New(fakeRepo{stored()}, true)
	w := get(t, f, "/v1/front-line/shapes/"+hash+".geojson", "")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" ||
		w.Header().Get("Content-Type") != "application/geo+json" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	for _, p := range []string{strings.Repeat("cd", 32) + ".geojson", hash + ".json", "x"} {
		if w := get(t, f, "/v1/front-line/shapes/"+p, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}
