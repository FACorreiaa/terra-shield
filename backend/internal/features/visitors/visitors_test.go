package visitors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"shield/internal/config"
	"shield/internal/server"
)

const web = "https://aegis.example"

// memStore is the store in memory; fail makes every call fail.
type memStore struct {
	mu        sync.Mutex
	salts     map[time.Time][]byte
	marks     map[string]bool
	days      map[time.Time]int64
	saltCalls int
	markCalls int
	since     time.Time
	fail      bool
}

func newMemStore() *memStore {
	return &memStore{salts: map[time.Time][]byte{}, marks: map[string]bool{}, days: map[time.Time]int64{}}
}

var errDown = errors.New("database down")

func (m *memStore) Salt(_ context.Context, day time.Time, fresh []byte) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saltCalls++
	if m.fail {
		return nil, errDown
	}
	if _, ok := m.salts[day]; !ok {
		m.salts[day] = fresh
	}
	return m.salts[day], nil
}

func (m *memStore) Mark(_ context.Context, day time.Time, mark []byte) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.markCalls++
	if m.fail {
		return false, errDown
	}
	k := day.Format(time.DateOnly) + string(mark)
	if m.marks[k] {
		return false, nil
	}
	m.marks[k] = true
	m.days[day]++
	return true, nil
}

func (m *memStore) Visits(_ context.Context, since time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.since = since
	if m.fail {
		return 0, errDown
	}
	var n int64
	for d, v := range m.days {
		if !d.Before(since) {
			n += v
		}
	}
	return n, nil
}

func (m *memStore) total() int64 {
	n, _ := m.Visits(context.Background(), time.Time{})
	return n
}

// ping is a /v1 route to count requests on.
type ping struct{}

func (ping) Name() string { return "ping" }
func (ping) Register(r *server.Routes) error {
	r.V1.GET("/ping", func(c *echo.Context) error { return c.String(http.StatusOK, "pong") })
	return nil
}

type harness struct {
	t     *testing.T
	store *memStore
	clock time.Time
	h     http.Handler
}

func newHarness(t *testing.T, secret string) *harness {
	t.Helper()
	h := &harness{t: t, store: newMemStore(), clock: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	logger := slog.New(slog.DiscardHandler)
	c := NewCounter(h.store, []string{web}, logger)
	c.now = func() time.Time { return h.clock }
	srv, err := server.New(
		&server.Deps{Config: config.Base{AllowedOrigins: web}, Logger: logger, Health: server.NewHealth(), Visits: c.Middleware()},
		[]server.Feature{ping{}, New(c, secret)},
	)
	if err != nil {
		t.Fatal(err)
	}
	h.h = srv.Handler
	return h
}

// visit sends one request as a browser at addr (Traefik's X-Forwarded-For).
func (h *harness) visit(method, origin, addr, agent string) int {
	h.t.Helper()
	req := httptest.NewRequestWithContext(h.t.Context(), method, "/v1/ping", nil)
	req.RemoteAddr = "10.42.0.9:4000"
	req.Header.Set("X-Forwarded-For", addr)
	req.Header.Set("User-Agent", agent)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if method == http.MethodOptions {
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, req)
	return w.Code
}

func (h *harness) metrics(authorization string) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequestWithContext(h.t.Context(), http.MethodGet, "/internal/metrics", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, req)
	return w
}

// A browser on the web app counts once a day: the same address and user
// agent again do not add to the day, another of either does, and the next
// day counts it again under a new salt.
func TestCountsEachBrowserOnceADay(t *testing.T) {
	h := newHarness(t, "")
	h.visit(http.MethodGet, web, "203.0.113.7", "Safari")
	h.visit(http.MethodGet, web, "203.0.113.7", "Safari")
	h.visit(http.MethodGet, web, "203.0.113.7", "Firefox")
	h.visit(http.MethodGet, web, "198.51.100.2", "Safari")
	if n := h.store.total(); n != 3 {
		t.Fatalf("%d visitors, want 3", n)
	}
	if h.store.markCalls != 3 {
		t.Errorf("%d store marks, want 3: a browser already seen today is remembered in memory", h.store.markCalls)
	}

	h.clock = h.clock.Add(16 * time.Hour) // 02:00 the next day
	h.visit(http.MethodGet, web, "203.0.113.7", "Safari")
	if n := h.store.total(); n != 4 {
		t.Fatalf("%d visitors after a new day, want 4", n)
	}
	if len(h.store.salts) != 2 || bytes.Equal(h.store.salts[time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)], h.store.salts[time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)]) {
		t.Fatalf("salts %d, want a different one per day", len(h.store.salts))
	}
}

// Only the web app counts: requests with no Origin (the Apple app, MCP
// clients, probes, scripts), from another origin, and CORS preflights do
// not.
func TestCountsOnlyTheWebApp(t *testing.T) {
	h := newHarness(t, "")
	h.visit(http.MethodGet, "", "203.0.113.7", "Shield/1 CFNetwork")
	h.visit(http.MethodGet, "https://elsewhere.example", "203.0.113.8", "Chrome")
	h.visit(http.MethodOptions, web, "203.0.113.9", "Chrome")
	if n := h.store.total(); n != 0 || h.store.saltCalls != 0 {
		t.Fatalf("%d visitors, %d salt loads, want none", n, h.store.saltCalls)
	}
}

// A failing store never fails the request, and is asked for the day's salt
// again only after retryAfter.
func TestAStoreOutageCostsNothing(t *testing.T) {
	h := newHarness(t, "")
	h.store.fail = true
	for range 3 {
		if code := h.visit(http.MethodGet, web, "203.0.113.7", "Safari"); code != http.StatusOK {
			t.Fatalf("status %d during an outage", code)
		}
	}
	if h.store.saltCalls != 1 {
		t.Fatalf("%d salt loads during an outage, want 1", h.store.saltCalls)
	}
	h.store.fail = false
	h.clock = h.clock.Add(retryAfter)
	h.visit(http.MethodGet, web, "203.0.113.7", "Safari")
	if n := h.store.total(); n != 1 {
		t.Fatalf("%d visitors after the outage, want 1", n)
	}
}

// facorreia.com/apps' contract, as every app serves it: the right bearer
// gets exactly {"users": N}, uncached; anything else is 401; with no
// secret the route does not exist.
func TestMetrics(t *testing.T) {
	h := newHarness(t, "shared-secret")
	h.visit(http.MethodGet, web, "203.0.113.7", "Safari")
	h.visit(http.MethodGet, web, "198.51.100.2", "Safari")

	w := h.metrics("Bearer shared-secret")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %q %s", w.Code, w.Header().Get("Cache-Control"), w.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body) != 1 || body["users"] != 2.0 {
		t.Fatalf("body %s %v", w.Body, err)
	}
	if want := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC); !h.store.since.Equal(want) {
		t.Errorf("summed from %v, want %v (30 days, today included)", h.store.since, want)
	}

	for _, a := range []string{"", "Bearer not-the-secret", "Bearer shared-secreT", "shared-secret"} {
		if w := h.metrics(a); w.Code != http.StatusUnauthorized {
			t.Errorf("authorization %q: %d", a, w.Code)
		}
	}
	if w := newHarness(t, "").metrics("Bearer anything"); w.Code != http.StatusNotFound {
		t.Errorf("no secret: %d, want 404", w.Code)
	}
}
