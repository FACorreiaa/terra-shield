package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
	"shield/internal/config"
	"shield/internal/domain"
	"shield/internal/server"
)

// eventsStub returns one earthquake for every search, and records the
// query.
type eventsStub struct{ last *domain.EventQuery }

const eventID = "0b4a5c56-6d1f-4b39-9a39-3c6a1f0e8a11"

func (s eventsStub) List(_ context.Context, q domain.EventQuery) ([]domain.EventRecord, bool, error) {
	*s.last = q
	return []domain.EventRecord{{ID: eventID, SourceID: "usgs", Event: domain.Event{Title: "M 6.1 - near Tokyo", Type: domain.TypeEarthquake}}}, false, nil
}

func (eventsStub) ConflictDeaths(context.Context, domain.EventQuery) (domain.ConflictDeaths, bool, error) {
	return domain.ConflictDeaths{}, false, nil
}

func (eventsStub) FirstSeen(context.Context) (time.Time, error) { return time.Time{}, nil }

func (eventsStub) Detail(context.Context, uuid.UUID) (domain.EventDetail, error) {
	return domain.EventDetail{}, domain.ErrNotFound
}

// serve runs the whole API server with only this feature, as a real MCP
// client reaches it.
func serve(t *testing.T, f *Feature) *httptest.Server {
	t.Helper()
	d := &server.Deps{Config: config.Base{}, Logger: slog.New(slog.DiscardHandler), Health: server.NewHealth()}
	srv, err := server.New(d, []server.Feature{f})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts
}

func registry(t *testing.T, last *domain.EventQuery) *tools.Registry {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) }
	r, err := tools.NewRegistry(append(tools.DataTools(tools.Deps{Events: eventsStub{last}, Now: now}), tools.ActionTools()...)...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func connect(t *testing.T, url string) *sdk.ClientSession {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: url + "/v1/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestServesTheDataToolsOnly(t *testing.T) {
	var last domain.EventQuery
	cs := connect(t, serve(t, New(registry(t, &last), "test", 0)).URL)

	if init := cs.InitializeResult(); init.Instructions != Instructions || init.ServerInfo.Name != "shield" {
		t.Errorf("initialize = %+v", init)
	}
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Errorf("%s annotations = %+v", tool.Name, tool.Annotations)
		}
		b, _ := json.Marshal(tool.InputSchema)
		if strings.Contains(string(b), "anyOf") || !strings.Contains(string(b), `"type":"object"`) {
			t.Errorf("%s schema = %s", tool.Name, b)
		}
	}
	// No client actions, and nothing that spends adsb.lol's quota.
	want := "search_events,get_event,list_countries,country_summary,what_changed,heat_detections,military_bases,historic_sites,data_sources"
	if got := strings.Join(names, ","); !sameSet(got, want) {
		t.Errorf("tools = %s", got)
	}
}

func sameSet(a, b string) bool {
	x, y := strings.Split(a, ","), strings.Split(b, ",")
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func TestCallsRunAsAskRunsThem(t *testing.T) {
	var last domain.EventQuery
	cs := connect(t, serve(t, New(registry(t, &last), "test", 0)).URL)

	res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "search_events", Arguments: map[string]any{"types": []string{"earthquake"}}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*sdk.TextContent).Text
	if res.IsError || !strings.Contains(text, eventID) || !strings.Contains(text, "near Tokyo") {
		t.Errorf("result %v: %s", res.IsError, text)
	}
	if !slices.Equal(last.Types, []domain.EventType{domain.TypeEarthquake}) {
		t.Errorf("query types = %v", last.Types)
	}

	// A bad input is the tool's own error, which the model can read and
	// correct, not a protocol failure.
	res, err = cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "search_events", Arguments: map[string]any{"types": []string{"meteor"}}})
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Content[0].(*sdk.TextContent).Text; !res.IsError || !strings.Contains(text, "meteor") {
		t.Errorf("bad input: %v %s", res.IsError, text)
	}

	// The tools the server does not serve cannot be called.
	for _, name := range []string{"aircraft_in_view", "map_fit", "events_highlight"} {
		if _, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: map[string]any{}}); err == nil {
			t.Errorf("%s was called", name)
		}
	}
}

// Stateless: no session to keep, so any pod answers any call, and only
// POST is served.
func TestStatelessOnlyPOST(t *testing.T) {
	ts := serve(t, New(registry(t, new(domain.EventQuery)), "test", 0))
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}`
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Mcp-Session-Id") != "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Errorf("initialize: %d, session %q, type %q", resp.StatusCode, resp.Header.Get("Mcp-Session-Id"), resp.Header.Get("Content-Type"))
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req, _ := http.NewRequestWithContext(t.Context(), method, ts.URL+"/v1/mcp", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d", method, resp.StatusCode)
		}
	}
}

func TestWithoutToolsIsUnavailable(t *testing.T) {
	ts := serve(t, New(nil, "test", 0))
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/mcp", strings.NewReader(`{}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

// blockingTools' one tool waits for its context to end, and reports how.
type blockingTools struct{ ended chan error }

func (blockingTools) DataSpecs() []llm.ToolSpec {
	return []llm.ToolSpec{{Name: "search_events", Description: "Search.", Input: llm.Object(llm.Field("query", llm.Optional(llm.String("Text."))))}}
}

func (b blockingTools) Run(ctx context.Context, _ *tools.Turn, call llm.ToolCall) llm.ToolResult {
	select {
	case <-ctx.Done():
		b.ended <- ctx.Err()
	case <-time.After(5 * time.Second):
		b.ended <- nil
	}
	return llm.ToolResult{CallID: call.ID, Content: `{"error":"canceled"}`, IsError: true}
}

// The SDK leaves a call running after its request ends on every protocol
// before 2026-07-28 (checked on go-sdk v1.9.1), so the call has a deadline
// of its own: a slow query cannot outlive the API's request timeout.
func TestACallEndsAtTheRequestTimeout(t *testing.T) {
	for _, version := range []string{"2025-06-18", "2025-11-25"} {
		t.Run(version, func(t *testing.T) {
			b := blockingTools{ended: make(chan error, 1)}
			f := New(b, "test", 100*time.Millisecond)
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_events","arguments":{}}}`
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/mcp", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Mcp-Protocol-Version", version)
			rec := httptest.NewRecorder()
			start := time.Now()
			f.handler.ServeHTTP(rec, req)
			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("the call ran %s", took)
			}
			select {
			case err := <-b.ended:
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("the tool's context ended with %v, want its deadline", err)
				}
			default:
				t.Fatal("the tool never ran")
			}
			if !strings.Contains(rec.Body.String(), `"isError":true`) {
				t.Errorf("answer = %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
