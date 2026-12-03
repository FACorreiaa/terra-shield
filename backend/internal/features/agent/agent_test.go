package agent

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"shield/internal/agent"
	"shield/internal/agent/llm"
	"shield/internal/agent/llm/llmtest"
	"shield/internal/agent/tools"
	"shield/internal/config"
	"shield/internal/domain"
	"shield/internal/server"
)

// memStore is an in-memory agent.Store.
type memStore struct {
	mu     sync.Mutex
	convs  map[uuid.UUID]domain.AgentConversation
	leased map[uuid.UUID]bool
	spent  int64
}

func newMemStore() *memStore {
	return &memStore{convs: map[uuid.UUID]domain.AgentConversation{}, leased: map[uuid.UUID]bool{}}
}

func (m *memStore) Acquire(_ context.Context, id uuid.UUID, _ time.Duration) (domain.AgentConversation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.convs[id]
	if !ok {
		return c, domain.ErrNotFound
	}
	if m.leased[id] {
		return c, domain.ErrConversationBusy
	}
	m.leased[id] = true
	return c, nil
}

func (m *memStore) Release(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.leased, id)
	return nil
}

func (m *memStore) Save(_ context.Context, c *domain.AgentConversation, _ *uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.convs[c.ID] = *c
	delete(m.leased, c.ID)
	return nil
}

func (m *memStore) Delete(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.convs, id)
	return nil
}

func (m *memStore) AddUsage(_ context.Context, u domain.AgentUsage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.spent += u.CostMicros
	return nil
}

func (m *memStore) SpentMicros(context.Context, time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.spent, nil
}

type harness struct {
	srv   http.Handler
	store *memStore
	fake  *llmtest.Provider
	feat  *Feature
}

func newHarness(t *testing.T, cfg agent.Config, limits Limits, replies ...llmtest.Reply) *harness {
	t.Helper()
	fake := llmtest.New("anthropic", replies...)
	reg, err := tools.NewRegistry(tools.ActionTools()...)
	if err != nil {
		t.Fatal(err)
	}
	store := newMemStore()
	svc, err := agent.New([]llm.Provider{fake}, reg, store, cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return newHarnessWith(t, svc, store, fake, limits)
}

func newHarnessWith(t *testing.T, svc Service, store *memStore, fake *llmtest.Provider, limits Limits) *harness {
	t.Helper()
	return newHarnessConfig(t, config.Base{}, svc, store, fake, limits)
}

func newHarnessConfig(t *testing.T, cfg config.Base, svc Service, store *memStore, fake *llmtest.Provider, limits Limits) *harness {
	t.Helper()
	f := New(svc, limits, nil)
	d := &server.Deps{Config: cfg, Logger: slog.New(slog.DiscardHandler), Health: server.NewHealth()}
	srv, err := server.New(d, []server.Feature{f})
	if err != nil {
		t.Fatal(err)
	}
	return &harness{srv: srv.Handler, store: store, fake: fake, feat: f}
}

func (h *harness) do(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	w := httptest.NewRecorder()
	h.srv.ServeHTTP(w, req)
	return w
}

// sseEvents parses a recorded stream into event names and data.
func sseEvents(body string) (names []string, data []map[string]any) {
	for _, block := range strings.Split(body, "\n\n") {
		var name, payload string
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				payload = strings.TrimPrefix(line, "data: ")
			}
		}
		if name == "" {
			continue
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(payload), &m)
		names, data = append(names, name), append(data, m)
	}
	return names, data
}

func TestInfo(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{TurnsPerHour: 20, TurnsPerDay: 60, MaxSteps: 8, TurnTimeout: 90 * time.Second})
	w := h.do(t, http.MethodGet, "/v1/agent", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var info infoJSON
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.DefaultProvider != "anthropic" || len(info.Providers) != 1 || info.Providers[0].Model != "anthropic-model" ||
		info.Limits.TurnSeconds != 90 || info.Limits.MessageChars != 2000 || info.Disclaimer != Disclaimer {
		t.Errorf("info = %+v", info)
	}
}

func TestOffAndResting(t *testing.T) {
	off := newHarnessWith(t, nil, nil, nil, Limits{})
	for _, target := range []string{"/v1/agent"} {
		if w := off.do(t, http.MethodGet, target, ""); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "agent_off") {
			t.Errorf("off %s: %d %s", target, w.Code, w.Body)
		}
	}
	if w := off.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"hi"}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("off post: %d", w.Code)
	}

	h := newHarness(t, agent.Config{BudgetMicros: 10, Prices: map[string]agent.Price{"anthropic": {Input: 1, Output: 5}}}, Limits{})
	h.store.spent = 10
	if w := h.do(t, http.MethodGet, "/v1/agent", ""); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "agent_resting") {
		t.Errorf("resting info: %d %s", w.Code, w.Body)
	}
	if w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"hi"}`); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "agent_resting") {
		t.Errorf("resting post: %d %s", w.Code, w.Body)
	}
}

func TestTurnStreams(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{},
		llmtest.Reply{Calls: []llm.ToolCall{{ID: "1", Name: "map_fit", Input: json.RawMessage(`{"bbox":[-10,38,-8,40]}`)}}},
		llmtest.Reply{Text: "Here is Lisbon."},
	)
	body := `{"message":"  show Lisbon  ","context":{"zoom": 5,"regions":[]},"capabilities":["map.fit","future.thing"]}`
	w := h.do(t, http.MethodPost, "/v1/agent/messages", body)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/event-stream" || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("status %d, headers %v", w.Code, w.Header())
	}
	names, data := sseEvents(w.Body.String())
	if got := strings.Join(names, " "); got != "conversation tool action tool text text done" {
		t.Fatalf("events %s\n%s", got, w.Body)
	}
	if data[2]["type"] != "map.fit" {
		t.Errorf("action = %v", data[2])
	}
	var sent []llmtest.Message
	for _, c := range h.store.convs {
		_ = json.Unmarshal(c.Native, &sent)
	}
	if len(sent) == 0 || !strings.Contains(sent[0].Text, `"app":{"zoom":5,"regions":[]}`) || !strings.HasSuffix(sent[0].Text, "\nshow Lisbon") {
		t.Errorf("user message = %+v", sent)
	}

	// The limiter released the turn: the same IP may ask again.
	h.fake.Push(llmtest.Reply{Text: "Again."})
	if w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"again"}`); w.Code != http.StatusOK {
		t.Errorf("second turn: %d %s", w.Code, w.Body)
	}
}

func TestBadMessages(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{})
	for name, body := range map[string]string{
		"empty":           `{"message":"   "}`,
		"too long":        `{"message":"` + strings.Repeat("é", 2001) + `"}`,
		"unknown field":   `{"message":"hi","temperature":1}`,
		"bad id":          `{"message":"hi","conversationId":"x"}`,
		"bad provider":    `{"message":"hi","provider":"Not A Provider"}`,
		"context array":   `{"message":"hi","context":[1]}`,
		"context too big": `{"message":"hi","context":{"x":"` + strings.Repeat("a", 17*1024) + `"}}`,
		"not json":        `message=hi`,
		"two messages":    `{"message":"hi"}{"message":"hi"}`,
		"only controls":   `{"message":"\u0000\u0007"}`,
	} {
		if w := h.do(t, http.MethodPost, "/v1/agent/messages", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"hi","provider":"openai"}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "provider_off") {
		t.Errorf("disabled provider: %d %s", w.Code, w.Body)
	}
	if h.fake.Left() != 0 || len(h.fake.Offered) != 0 {
		t.Error("a refused request reached the model")
	}
}

func TestControlCharactersAreDropped(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{}, llmtest.Reply{Text: "One."})
	h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"a\u0000b\nc"}`)
	for _, c := range h.store.convs {
		if !strings.Contains(c.Summary, "User: ab\nc\n") {
			t.Errorf("summary %q", c.Summary)
		}
	}
	if len(h.store.convs) != 1 {
		t.Error("not answered")
	}
}

// brokenWriter fails once the stream's first event is out.
type brokenWriter struct {
	*httptest.ResponseRecorder
	writes int
}

func (w *brokenWriter) Write(b []byte) (int, error) {
	if w.writes++; w.writes > 1 {
		return 0, io.ErrClosedPipe
	}
	return w.ResponseRecorder.Write(b)
}

func TestFailedHeartbeatStopsTheTurn(t *testing.T) {
	h := newHarness(t, agent.Config{TurnTimeout: 10 * time.Second}, Limits{}, llmtest.Reply{Wait: true})
	h.feat.heartbeat = 10 * time.Millisecond
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/agent/messages", strings.NewReader(`{"message":"slow"}`))
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	h.srv.ServeHTTP(&brokenWriter{ResponseRecorder: httptest.NewRecorder()}, req)
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("the turn ran on for %s", d)
	}
}

func TestClientKey(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "::ffff:203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::/64",
		"fe80::1%eth0":         "fe80::/64",
		"not an address":       "not an address",
	} {
		if got := clientKey(in); got != want {
			t.Errorf("clientKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLimits(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{TurnsPerHour: 1, TurnsPerDay: 5}, llmtest.Reply{Text: "One."})
	if w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"one"}`); w.Code != http.StatusOK {
		t.Fatalf("first: %d", w.Code)
	}
	w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"two"}`)
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "turn_limit") || w.Header().Get("Retry-After") == "" {
		t.Errorf("hourly: %d %s %v", w.Code, w.Body, w.Header())
	}
	// A refused turn is refunded: a 400 never costs one.
	h2 := newHarness(t, agent.Config{}, Limits{TurnsPerHour: 1}, llmtest.Reply{Text: "x"})
	h2.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"hi","provider":"openai"}`)
	if w := h2.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"hi"}`); w.Code != http.StatusOK {
		t.Errorf("after a refused turn: %d %s", w.Code, w.Body)
	}
}

func TestBusyConversationIs409(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{}, llmtest.Reply{Text: "One."})
	h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"one"}`)
	var id uuid.UUID
	for k := range h.store.convs {
		id = k
	}
	h.store.leased[id] = true
	w := h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"two","conversationId":"`+id.String()+`"}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "conversation_busy") {
		t.Errorf("busy: %d %s", w.Code, w.Body)
	}
}

func TestDelete(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{}, llmtest.Reply{Text: "One."})
	h.do(t, http.MethodPost, "/v1/agent/messages", `{"message":"one"}`)
	for id := range h.store.convs {
		if w := h.do(t, http.MethodDelete, "/v1/agent/conversations/"+id.String(), ""); w.Code != http.StatusNoContent {
			t.Errorf("delete: %d", w.Code)
		}
	}
	if len(h.store.convs) != 0 {
		t.Error("not deleted")
	}
	if w := h.do(t, http.MethodDelete, "/v1/agent/conversations/nope", ""); w.Code != http.StatusBadRequest {
		t.Errorf("bad id: %d", w.Code)
	}
}

func TestHeartbeat(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{}, llmtest.Reply{Wait: true})
	h.feat.heartbeat = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/agent/messages", strings.NewReader(`{"message":"slow"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.srv.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), ": ping\n\n") {
		t.Errorf("no heartbeat in %q", w.Body)
	}
	if len(h.store.convs) != 0 {
		t.Error("a stopped turn was saved")
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(2, 3)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	if v, _ := l.take("a"); v != allowed {
		t.Fatal("first")
	}
	if v, _ := l.take("a"); v != busy {
		t.Error("two at once")
	}
	if v, _ := l.take("b"); v != allowed {
		t.Error("another client")
	}
	l.done("a")
	l.take("a")
	l.done("a")
	if v, wait := l.take("a"); v != hourly || wait != time.Hour {
		t.Errorf("hourly %v %v", v, wait)
	}
	now = now.Add(time.Hour)
	l.take("a")
	l.done("a")
	now = now.Add(time.Hour)
	if v, _ := l.take("a"); v != daily {
		t.Errorf("daily %v", v)
	}
	now = now.Add(23 * time.Hour)
	if v, _ := l.take("a"); v != allowed {
		t.Errorf("next day %v", v)
	}
	l.done("a")
	l.done("b")
	now = now.Add(25 * time.Hour)
	l.take("c")
	if _, ok := l.clients["b"]; ok {
		t.Error("idle client kept")
	}
}

// The server's middleware treats a turn as a stream: no request timeout,
// no gzip, and browsers may POST JSON across origins.
func TestServerTreatsTurnsAsStreams(t *testing.T) {
	fake := llmtest.New("anthropic", llmtest.Reply{Wait: true})
	reg, _ := tools.NewRegistry(tools.ActionTools()...)
	store := newMemStore()
	svc, err := agent.New([]llm.Provider{fake}, reg, store, agent.Config{TurnTimeout: 150 * time.Millisecond}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Base{RequestTimeout: 20 * time.Millisecond, AllowedOrigins: "https://shield.example"}
	h := newHarnessConfig(t, cfg, svc, store, fake, Limits{})
	h.feat.heartbeat = 10 * time.Millisecond

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/agent/messages", strings.NewReader(`{"message":"slow"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.srv.ServeHTTP(w, req)
	if w.Header().Get("Content-Encoding") != "" {
		t.Error("turn was gzipped")
	}
	names, data := sseEvents(w.Body.String())
	// The 20 ms request timeout did not cut it: the turn's own 150 ms
	// deadline ended it, after heartbeats.
	if len(names) != 2 || names[1] != "error" || data[1]["code"] != "timeout" || strings.Count(w.Body.String(), ": ping") < 3 {
		t.Errorf("events %v %v\n%s", names, data, w.Body)
	}

	pre := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/v1/agent/messages", nil)
	pre.Header.Set("Origin", "https://shield.example")
	pre.Header.Set("Access-Control-Request-Method", "POST")
	pre.Header.Set("Access-Control-Request-Headers", "content-type")
	pw := httptest.NewRecorder()
	h.srv.ServeHTTP(pw, pre)
	if !strings.Contains(pw.Header().Get("Access-Control-Allow-Methods"), "POST") ||
		!strings.Contains(strings.ToLower(pw.Header().Get("Access-Control-Allow-Headers")), "content-type") {
		t.Errorf("preflight: %d %v", pw.Code, pw.Header())
	}
}

func TestJSONOnly(t *testing.T) {
	h := newHarness(t, agent.Config{}, Limits{TurnsPerHour: 1})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/agent/messages", strings.NewReader(`{"message":"hi"}`))
	req.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	h.srv.ServeHTTP(w, req)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", w.Code)
	}
	if h.fake.Left() != 0 || len(h.fake.Offered) != 0 {
		t.Error("reached the model")
	}
}

func TestBudgetNeedsPrices(t *testing.T) {
	reg, _ := tools.NewRegistry(tools.ActionTools()...)
	p := []llm.Provider{llmtest.New("anthropic")}
	if _, err := agent.New(p, reg, newMemStore(), agent.Config{BudgetMicros: 1}, nil); err == nil {
		t.Error("a budget with an unpriced provider was accepted")
	}
	if _, err := agent.New(p, reg, newMemStore(), agent.Config{BudgetMicros: 1, Prices: map[string]agent.Price{"anthropic": {Input: 1, Output: 5}}}, nil); err != nil {
		t.Error(err)
	}
}
