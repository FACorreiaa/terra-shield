package stub_test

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
	"shield/internal/agent/messages"
	"shield/internal/agent/messages/stub"
	"shield/internal/agent/tools"
	"shield/internal/domain"
)

// The stub runs the real adapter, loop and tools; only the store and the
// events are in memory here.

type events struct{ list []domain.EventRecord }

func (e events) List(context.Context, domain.EventQuery) ([]domain.EventRecord, bool, error) {
	return e.list, false, nil
}

func (events) ConflictDeaths(context.Context, domain.EventQuery) (domain.ConflictDeaths, bool, error) {
	return domain.ConflictDeaths{}, false, nil
}

func (events) FirstSeen(context.Context) (time.Time, error) { return time.Time{}, nil }

func (events) Detail(context.Context, uuid.UUID) (domain.EventDetail, error) {
	return domain.EventDetail{}, domain.ErrNotFound
}

type store struct {
	mu    sync.Mutex
	convs map[uuid.UUID]agent.Conversation
}

func (s *store) Acquire(_ context.Context, id uuid.UUID, _ time.Duration) (agent.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.convs[id]
	if !ok {
		return c, domain.ErrNotFound
	}
	return c, nil
}
func (s *store) Release(context.Context, uuid.UUID) error { return nil }
func (s *store) Save(_ context.Context, c *agent.Conversation, replaces *uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if replaces != nil {
		delete(s.convs, *replaces)
	}
	s.convs[c.ID] = *c
	return nil
}
func (s *store) Delete(context.Context, uuid.UUID) error               { return nil }
func (s *store) AddUsage(context.Context, domain.AgentUsage) error     { return nil }
func (s *store) SpentMicros(context.Context, time.Time) (int64, error) { return 0, nil }

type turn struct {
	names []string
	data  []any
}

func (t *turn) text() string {
	var b strings.Builder
	for i, n := range t.names {
		if n == "text" {
			b.WriteString(t.data[i].(map[string]any)["delta"].(string))
		}
	}
	return b.String()
}

func (t *turn) find(name string) map[string]any {
	for i, n := range t.names {
		if n == name {
			m, _ := t.data[i].(map[string]any)
			return m
		}
	}
	return nil
}

func newService(t *testing.T) (*agent.Service, *store) {
	t.Helper()
	srv := httptest.NewServer(stub.Handler(0))
	t.Cleanup(srv.Close)
	p, err := messages.New(messages.Options{APIKey: "stub", BaseURL: srv.URL, Model: stub.Model, Effort: "low", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	quake := domain.EventRecord{ID: "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11", SourceID: "usgs", Event: domain.Event{
		Type: domain.TypeEarthquake, Title: "M 5.2 - 30 km SW of Lisbon", Severity: "moderate",
	}}
	reg, err := tools.NewRegistry(append(tools.DataTools(tools.Deps{Events: events{[]domain.EventRecord{quake}}, Now: time.Now}), tools.ActionTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	st := &store{convs: map[uuid.UUID]agent.Conversation{}}
	svc, err := agent.New([]llm.Provider{p}, reg, st, agent.Config{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return svc, st
}

func ask(t *testing.T, svc *agent.Service, req agent.Request) *turn {
	t.Helper()
	req.Capabilities = []string{"map.fit", "events.highlight", "event.open"}
	run, err := svc.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	out := &turn{}
	run.Stream(context.Background(), func(e agent.Event) error {
		b, _ := json.Marshal(e.Data)
		var m any
		_ = json.Unmarshal(b, &m)
		out.names, out.data = append(out.names, e.Name), append(out.data, m)
		return nil
	})
	return out
}

func TestAnswerWithCitations(t *testing.T) {
	svc, _ := newService(t)
	got := ask(t, svc, agent.Request{Message: "Any earthquakes near Lisbon?"})
	done := got.find("done")
	if done == nil || !strings.Contains(got.text(), "M 5.2 - 30 km SW of Lisbon") || !strings.Contains(got.text(), "Ask stub") {
		t.Fatalf("events %v, text %q", got.names, got.text())
	}
	if c, _ := done["citations"].([]any); len(c) != 1 || got.find("action")["type"] != "events.highlight" {
		t.Errorf("done %v, events %v", done, got.names)
	}
}

func TestActionWithoutWordsThenAFollowUp(t *testing.T) {
	svc, st := newService(t)
	got := ask(t, svc, agent.Request{Message: "zoom to Lisbon"})
	if got.find("done") == nil || got.text() != "" || got.find("action")["type"] != "map.fit" {
		t.Fatalf("events %v, text %q", got.names, got.text())
	}
	id, _ := uuid.Parse(got.find("conversation")["id"].(string))
	// The next turn replays a transcript that ends on tool results.
	next := ask(t, svc, agent.Request{ConversationID: &id, Message: "and quakes there?"})
	if next.find("done") == nil || next.find("conversation")["id"] != id.String() {
		t.Errorf("events %v", next.names)
	}
	if c := st.convs[id]; c.Turns != 2 {
		t.Errorf("%d turns", c.Turns)
	}
}

func TestErrorOnRequest(t *testing.T) {
	svc, _ := newService(t)
	if e := ask(t, svc, agent.Request{Message: "please error"}).find("error"); e == nil || e["code"] != agent.CodeUnavailable {
		t.Errorf("error = %v", e)
	}
}

func TestHaikuRulesAreEnforced(t *testing.T) {
	srv := httptest.NewServer(stub.Handler(0))
	defer srv.Close()
	for name, body := range map[string]string{
		"temperature": `{"temperature":0.2,"messages":[{"role":"user","content":"<context>{}</context>\nhi"}]}`,
		"prefill":     `{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"Sure"}]}`,
	} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/v1/messages", strings.NewReader(body))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

// post sends one first-step request for question and reads the stream to
// its end, or until ctx ends.
func post(ctx context.Context, t *testing.T, url, question string) error {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"model": stub.Model, "max_tokens": 1024,
		"messages": []any{map[string]any{"role": "user", "content": "<context>{}</context>\n" + question}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/messages", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// "slow" slows its own answer only. It used to multiply the handler's
// shared delay, so every "slow" message made every later answer ten times
// slower, until each turn hit the step timeout (Apple session, 2026-12-12).
func TestSlowDoesNotCarryOver(t *testing.T) {
	srv := httptest.NewServer(stub.Handler(20 * time.Millisecond))
	t.Cleanup(srv.Close)
	for range 2 {
		if err := post(t.Context(), t, srv.URL, "slow quakes?"); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	if err := post(t.Context(), t, srv.URL, "quakes?"); err != nil {
		t.Fatal(err)
	}
	// "Let me check.\n\n" is two pauses: 40 ms. Two carried-over "slow"s
	// would make it 4 s.
	if d := time.Since(start); d > time.Second {
		t.Errorf("a plain answer took %s after two slow ones", d)
	}
}

// When the client leaves (Stop), the handler stops at the next pause
// instead of writing out the rest of the answer.
func TestLeavingEndsTheStream(t *testing.T) {
	done := make(chan struct{}, 1)
	h := stub.Handler(time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		done <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_ = post(ctx, t, srv.URL, "slow quakes?") // 10 s of pauses
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the handler kept streaming after the client left")
	}
}
