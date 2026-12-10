package messages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"shield/internal/agent/llm"
)

// The stub replays SSE hand-built from the Messages API's streaming docs.
// Tests never use a real key.

type reply struct {
	status     int
	body       string // SSE when status is 200, a JSON error otherwise
	retryAfter string
	hang       bool // after the body, keep the stream open
}

type stub struct {
	t       *testing.T
	mu      sync.Mutex
	replies []reply
	bodies  []map[string]any
	headers []http.Header
}

func newStub(t *testing.T, replies ...reply) (*stub, *httptest.Server) {
	t.Helper()
	s := &stub{t: t, replies: replies}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	return s, srv
}

func (s *stub) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		s.t.Errorf("request body is not JSON: %v", err)
	}
	s.mu.Lock()
	s.bodies = append(s.bodies, body)
	s.headers = append(s.headers, r.Header.Clone())
	if len(s.replies) == 0 {
		s.mu.Unlock()
		s.t.Errorf("unexpected request %d", len(s.bodies))
		http.Error(w, "no reply", http.StatusInternalServerError)
		return
	}
	rep := s.replies[0]
	s.replies = s.replies[1:]
	s.mu.Unlock()
	s.checkContent(body)
	if r.URL.Path != "/v1/messages" {
		s.t.Errorf("path %q", r.URL.Path)
	}
	if rep.retryAfter != "" {
		w.Header().Set("Retry-After", rep.retryAfter)
	}
	if rep.status != http.StatusOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rep.status)
		_, _ = io.WriteString(w, rep.body)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, rep.body)
	if rep.hang {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

// checkContent refuses what the API answers 400 to: a message without
// content, a blank text block, and a tool call without its result.
func (s *stub) checkContent(body map[string]any) {
	open := map[any]bool{}
	msgs, _ := body["messages"].([]any)
	for i, m := range msgs {
		blocks, _ := m.(map[string]any)["content"].([]any)
		if len(blocks) == 0 {
			s.t.Errorf("message %d has no content", i)
		}
		for _, b := range blocks {
			switch b := b.(map[string]any); b["type"] {
			case "text":
				if text, _ := b["text"].(string); strings.TrimSpace(text) == "" {
					s.t.Errorf("message %d has a blank text block", i)
				}
			case "tool_use":
				open[b["id"]] = true
			case "tool_result":
				delete(open, b["tool_use_id"])
			}
		}
	}
	if len(open) > 0 {
		s.t.Errorf("tool calls without a result: %v", open)
	}
}

func (s *stub) requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.bodies)
}

func (s *stub) body(i int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i >= len(s.bodies) {
		s.t.Fatalf("request %d was never made (%d made)", i, len(s.bodies))
	}
	return s.bodies[i]
}

func event(name string, data string) string {
	return "event: " + name + "\ndata: " + data + "\n\n"
}

const msgStart = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1200,"output_tokens":1,"cache_read_input_tokens":900,"cache_creation_input_tokens":300}}}`

func msgEnd(stop string, out int) string {
	return event("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_sequence":null},"usage":{"output_tokens":%d}}`, stop, out)) +
		event("message_stop", `{"type":"message_stop"}`)
}

// thinkingBlock comes first in a reply, always.
func thinkingBlock(sig string) string {
	const i = 0
	return event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"thinking","thinking":"","signature":""}}`, i)) +
		event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"thinking_delta","thinking":"Look it up."}}`, i)) +
		event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"signature_delta","signature":%q}}`, i, sig)) +
		event("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, i))
}

func textBlock(i int, parts ...string) string {
	s := event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, i))
	for _, p := range parts {
		s += event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%q}}`, i, p))
	}
	return s + event("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, i))
}

func toolBlock(i int, id string, jsonParts ...string) string {
	s := event("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":%q,"name":%q,"input":{}}}`, i, id, searchTool.Name))
	for _, p := range jsonParts {
		s += event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%q}}`, i, p))
	}
	return s + event("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, i))
}

func sse(parts ...string) reply {
	return reply{status: http.StatusOK, body: event("message_start", msgStart) + strings.Join(parts, "")}
}

func apiError(status int, typ, msg string) reply {
	return reply{status: status, body: fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":%q}}`, typ, msg)}
}

func provider(t *testing.T, url string, mod func(*Options)) *Provider {
	t.Helper()
	o := Options{APIKey: "test-key", BaseURL: url, Model: "claude-haiku-5-5", Effort: "low", MaxRetries: -1}
	if mod != nil {
		mod(&o)
	}
	p, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var searchTool = llm.ToolSpec{
	Name:        "search_events",
	Description: "Search events.",
	Input: llm.Object(
		llm.Field("query", llm.String("Free text.")),
		llm.Field("types", llm.Optional(llm.Array("Event types.", llm.String("A type.", "earthquake", "flood")))),
		llm.Field("limit", llm.Optional(llm.Integer("At most this many."))),
	),
}

func TestRequestFollowsHaikuRules(t *testing.T) {
	stub, srv := newStub(t, sse(textBlock(0, "Hi."), msgEnd("end_turn", 3)))
	sess, err := provider(t, srv.URL, nil).NewSession("You are Ask.", nil)
	if err != nil {
		t.Fatal(err)
	}
	sess.AddUser("hello")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	b := stub.body(0)

	for _, k := range []string{"temperature", "top_p", "top_k", "tool_choice", "stop_sequences"} {
		if _, ok := b[k]; ok {
			t.Errorf("request sends %q; Haiku 5.5 answers 400 to sampling params and forced tool choice", k)
		}
	}
	if b["model"] != "claude-haiku-5-5" || b["stream"] != true || b["max_tokens"] != float64(defaultMaxTokens) {
		t.Errorf("model/stream/max_tokens = %v/%v/%v", b["model"], b["stream"], b["max_tokens"])
	}
	if th, _ := b["thinking"].(map[string]any); th["type"] != "adaptive" {
		t.Errorf("thinking = %v, want adaptive", b["thinking"])
	}
	if oc, _ := b["output_config"].(map[string]any); oc["effort"] != "low" {
		t.Errorf("output_config = %v, want effort low", b["output_config"])
	}
	if cc, _ := b["cache_control"].(map[string]any); cc["type"] != "ephemeral" {
		t.Errorf("top-level cache_control = %v", b["cache_control"])
	}
	sys, _ := b["system"].([]any)
	if len(sys) != 1 {
		t.Fatalf("system = %v", b["system"])
	}
	if blk, _ := sys[0].(map[string]any); blk["text"] != "You are Ask." || blk["cache_control"] == nil {
		t.Errorf("system block = %v: want the prompt with a cache breakpoint", blk)
	}

	msgs, _ := b["messages"].([]any)
	if last, _ := msgs[len(msgs)-1].(map[string]any); last["role"] != "user" {
		t.Errorf("last message role %v: an assistant last message is prefill", last["role"])
	}

	tools, _ := b["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", b["tools"])
	}
	tool, _ := tools[0].(map[string]any)
	if _, strict := tool["strict"]; tool["name"] != "search_events" || strict {
		t.Errorf("tool = %v: want search_events, not strict (the API caps strict tools' optional parameters at 24)", tool)
	}
	schema, _ := tool["input_schema"].(map[string]any)
	if schema["type"] != "object" || schema["additionalProperties"] != false {
		t.Errorf("input_schema = %v: want an object closed to other fields", schema)
	}
	if req, _ := schema["required"].([]any); len(req) != 1 || req[0] != "query" {
		t.Errorf("required = %v: want only the non-optional query", schema["required"])
	}
	raw, _ := json.Marshal(schema)
	for _, kw := range []string{"anyOf", `"null"`, "minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems", "pattern", "format"} {
		if strings.Contains(string(raw), `"`+strings.Trim(kw, `"`)+`"`) {
			t.Errorf("schema has %s: no bounds (the tools enforce them) and no unions (optional means not required)", kw)
		}
	}

	stub.mu.Lock()
	h := stub.headers[0]
	stub.mu.Unlock()
	if h.Get("Authorization") != "Bearer test-key" || h.Get("Anthropic-Version") == "" {
		t.Errorf("headers: authorization %q, anthropic-version %q", h.Get("Authorization"), h.Get("Anthropic-Version"))
	}
}

func TestThinkingOffWhenBudgetIsSmall(t *testing.T) {
	for _, tc := range []struct {
		name string
		mod  func(*Options)
	}{
		{"setting", func(o *Options) { o.Thinking = "disabled" }},
		{"max tokens", func(o *Options) { o.MaxTokens = 512 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub, srv := newStub(t, sse(textBlock(0, "Hi."), msgEnd("end_turn", 3)))
			sess, _ := provider(t, srv.URL, tc.mod).NewSession("s", nil)
			sess.AddUser("hello")
			if _, err := sess.Step(context.Background(), nil, nil); err != nil {
				t.Fatal(err)
			}
			if th, _ := stub.body(0)["thinking"].(map[string]any); th["type"] != "disabled" {
				t.Errorf("thinking = %v, want disabled", th)
			}
			if _, ok := stub.body(0)["tools"]; ok {
				t.Error("tools sent with none offered")
			}
		})
	}
}

func TestToolStepReplaysTranscriptExactly(t *testing.T) {
	stub, srv := newStub(t,
		sse(thinkingBlock("sig-abc"), textBlock(1, "Let me ", "check."),
			toolBlock(2, "toolu_1", `{"types":["earth`, `quake"],"limit":null}`),
			msgEnd("tool_use", 40)),
		sse(textBlock(0, "USGS reports one."), msgEnd("end_turn", 12)),
	)
	p := provider(t, srv.URL, nil)
	sess, _ := p.NewSession("s", nil)
	sess.AddUser("any quakes?")

	var deltas []string
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(deltas, "|") != "Let me |check." {
		t.Errorf("deltas = %q: only text, not thinking, reaches the client", deltas)
	}
	if res.Stop != llm.StopToolUse || res.Text != "Let me check." || len(res.Calls) != 1 {
		t.Fatalf("result = %+v", res)
	}
	call := res.Calls[0]
	if call.ID != "toolu_1" || call.Name != "search_events" {
		t.Errorf("call = %+v", call)
	}
	var in struct {
		Types []string `json:"types"`
		Limit *int     `json:"limit"`
	}
	if err := json.Unmarshal(call.Input, &in); err != nil || len(in.Types) != 1 || in.Types[0] != "earthquake" || in.Limit != nil {
		t.Errorf("input %s: %v", call.Input, err)
	}
	want := llm.Usage{InputTokens: 1200, OutputTokens: 40, CacheReadTokens: 900, CacheWriteTokens: 300}
	if res.Usage != want {
		t.Errorf("usage = %+v, want %+v", res.Usage, want)
	}

	sess.AddToolResults([]llm.ToolResult{{CallID: "toolu_1", Name: "search_events", Content: `{"events":[]}`}}, "One step left.")

	// Save and resume, as a turn does across requests.
	native, err := sess.Native()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := p.NewSession("s", native)
	if err != nil {
		t.Fatal(err)
	}
	again, err := resumed.Native()
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(native) {
		t.Errorf("transcript changed on resume:\n%s\n%s", native, again)
	}
	res, err = resumed.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stop != llm.StopDone || res.Text != "USGS reports one." || res.Calls != nil {
		t.Errorf("final = %+v", res)
	}

	msgs, _ := stub.body(1)["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("second request has %d messages, want user, assistant, user", len(msgs))
	}
	asst, _ := msgs[1].(map[string]any)
	blocks, _ := asst["content"].([]any)
	if asst["role"] != "assistant" || len(blocks) != 3 {
		t.Fatalf("assistant message = %v", asst)
	}
	th, _ := blocks[0].(map[string]any)
	if th["type"] != "thinking" || th["signature"] != "sig-abc" || th["thinking"] != "Look it up." {
		t.Errorf("thinking block not replayed unchanged: %v", th)
	}
	tu, _ := blocks[2].(map[string]any)
	if tu["type"] != "tool_use" || tu["id"] != "toolu_1" {
		t.Errorf("tool_use block = %v", tu)
	}
	user, _ := msgs[2].(map[string]any)
	ublocks, _ := user["content"].([]any)
	if len(ublocks) != 2 {
		t.Fatalf("tool result message = %v", user)
	}
	tr, _ := ublocks[0].(map[string]any)
	note, _ := ublocks[1].(map[string]any)
	if tr["type"] != "tool_result" || tr["tool_use_id"] != "toolu_1" || note["type"] != "text" || note["text"] != "One step left." {
		t.Errorf("tool result blocks = %v", ublocks)
	}
}

func TestStopReasons(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply reply
		want  error
		stop  llm.Stop
	}{
		{"end turn", sse(textBlock(0, "Done."), msgEnd("end_turn", 2)), nil, llm.StopDone},
		{"max tokens with text keeps the answer", sse(textBlock(0, "Partial"), msgEnd("max_tokens", 9)), nil, llm.StopDone},
		{"max tokens spent thinking", sse(thinkingBlock("s"), msgEnd("max_tokens", 9)), llm.ErrTruncated, ""},
		{"max tokens mid tool call", sse(toolBlock(0, "toolu_1", `{"types":null,"limit":null}`), msgEnd("max_tokens", 9)), llm.ErrTruncated, ""},
		{"refusal", sse(msgEnd("refusal", 1)), llm.ErrRefused, ""},
		{"context window", sse(msgEnd("model_context_window_exceeded", 1)), llm.ErrTruncated, ""},
		{"tool use without a call", sse(textBlock(0, "x"), msgEnd("tool_use", 1)), llm.ErrUnavailable, ""},
		{"unknown stop", sse(textBlock(0, "x"), msgEnd("pause_turn", 1)), llm.ErrUnavailable, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, srv := newStub(t, tc.reply)
			sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
			sess.AddUser("q")
			before, _ := sess.Native()
			res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
			if !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if err != nil {
				if !llm.Failover(err) {
					t.Errorf("%v should fail over", err)
				}
				if after, _ := sess.Native(); string(after) != string(before) {
					t.Error("a failed step changed the transcript")
				}
				if res.Usage.InputTokens != 1200 {
					t.Errorf("a failed step still meters its tokens: usage %+v", res.Usage)
				}
				return
			}
			if res.Stop != tc.stop {
				t.Errorf("stop = %q, want %q", res.Stop, tc.stop)
			}
		})
	}
}

func TestErrorClasses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reply    reply
		want     error
		failover bool
	}{
		{"overloaded", apiError(529, "overloaded_error", "Overloaded"), llm.ErrUnavailable, true},
		{"server error", apiError(500, "api_error", "Internal"), llm.ErrUnavailable, true},
		{"rate limited", apiError(429, "rate_limit_error", "Slow down"), llm.ErrUnavailable, true},
		{"bad key", apiError(401, "authentication_error", "invalid x-api-key"), llm.ErrUnavailable, true},
		{"workspace cap", apiError(400, "invalid_request_error", "You have reached your specified workspace API usage limits."), llm.ErrOutOfCredits, true},
		{"no credit", apiError(400, "invalid_request_error", "Your credit balance is too low to access the Anthropic API."), llm.ErrOutOfCredits, true},
		{"payment", apiError(402, "billing_error", "Payment required"), llm.ErrOutOfCredits, true},
		{"retired model", apiError(404, "not_found_error", "model: claude-haiku-5-5"), llm.ErrUnavailable, true},
		{"bad request", apiError(400, "invalid_request_error", "temperature: not supported"), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, srv := newStub(t, tc.reply)
			sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
			sess.AddUser("q")
			_, err := sess.Step(context.Background(), nil, nil)
			if err == nil {
				t.Fatal("no error")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if llm.Failover(err) != tc.failover {
				t.Errorf("failover(%v) = %v, want %v", err, !tc.failover, tc.failover)
			}
			if strings.Contains(err.Error(), "test-key") {
				t.Error("the error carries the API key")
			}
		})
	}
}

// After its actions the model may end with nothing, or with a blank block.
// The loop decides what that means; the next turn must still be accepted.
func TestSilentEndKeepsTheTranscriptValid(t *testing.T) {
	for name, silent := range map[string]reply{
		"no block":       sse(msgEnd("end_turn", 1)),
		"blank text":     sse(textBlock(0), msgEnd("end_turn", 1)),
		"spaces":         sse(textBlock(0, " \n"), msgEnd("end_turn", 1)),
		"only thinking":  sse(thinkingBlock("s"), msgEnd("end_turn", 1)),
		"thinking blank": sse(thinkingBlock("s"), textBlock(1), msgEnd("end_turn", 1)),
	} {
		t.Run(name, func(t *testing.T) {
			_, srv := newStub(t,
				sse(textBlock(0), toolBlock(1, "toolu_2", `{}`), msgEnd("tool_use", 5)),
				silent, sse(textBlock(0, "Hello."), msgEnd("end_turn", 3)))
			p := provider(t, srv.URL, nil)
			sess, _ := p.NewSession("s", nil)
			sess.AddUser("zoom to Lisbon")
			if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
				t.Fatal(err)
			}
			sess.AddToolResults([]llm.ToolResult{{CallID: "toolu_2", Content: `{}`}}, "")
			res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
			if err != nil || res.Stop != llm.StopDone || res.Text != "" {
				t.Fatalf("%+v, %v", res, err)
			}
			native, err := sess.Native()
			if err != nil {
				t.Fatal(err)
			}
			next, err := p.NewSession("s", native)
			if err != nil {
				t.Fatal(err)
			}
			next.AddUser("thanks")
			if res, err = next.Step(context.Background(), nil, nil); err != nil || res.Text != "Hello." {
				t.Errorf("next turn: %+v, %v", res, err)
			}
		})
	}
}

// Asked again in the same session after a silent end, the request ends
// with the tool results and the question, both from the user, and no
// empty assistant message between them.
func TestAskingAgainAfterASilentEnd(t *testing.T) {
	stub, srv := newStub(t,
		sse(textBlock(0, "Let me check."), toolBlock(1, "toolu_2", `{}`), msgEnd("tool_use", 5)),
		sse(msgEnd("end_turn", 1)),
		sse(textBlock(0, "One quake."), msgEnd("end_turn", 3)))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("quakes?")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: "toolu_2", Content: `{}`}}, "")
	if res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil || res.Text != "" {
		t.Fatalf("%+v, %v", res, err)
	}
	sess.AddUser("Please answer the question now.")
	if res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil || res.Text != "One quake." {
		t.Fatalf("%+v, %v", res, err)
	}
	msgs, _ := stub.body(2)["messages"].([]any)
	var shape []string
	for _, m := range msgs {
		m := m.(map[string]any)
		first := m["content"].([]any)[0].(map[string]any)["type"]
		shape = append(shape, fmt.Sprintf("%v:%v", m["role"], first))
	}
	if got := strings.Join(shape, " "); got != "user:text assistant:text user:tool_result user:text" {
		t.Errorf("request messages %s", got)
	}
}

func TestACallIsRunWhateverTheStopReason(t *testing.T) {
	_, srv := newStub(t, sse(toolBlock(0, "toolu_1", `{}`), msgEnd("end_turn", 5)))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	if res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil || res.Stop != llm.StopToolUse || len(res.Calls) != 1 {
		t.Errorf("%+v, %v", res, err)
	}
}

func TestRetries(t *testing.T) {
	overloaded := apiError(529, "overloaded_error", "Overloaded")
	soon, late, date := overloaded, overloaded, overloaded
	soon.retryAfter, late.retryAfter, date.retryAfter = "0", "60", time.Now().Add(time.Minute).UTC().Format(time.RFC1123)
	ok := sse(textBlock(0, "Hi."), msgEnd("end_turn", 1))
	for _, tc := range []struct {
		name     string
		replies  []reply
		requests int
		want     error
	}{
		{"retried once", []reply{soon, ok}, 2, nil},
		{"then given up", []reply{soon, soon}, 2, llm.ErrUnavailable},
		{"a long wait is not waited out", []reply{late}, 1, llm.ErrUnavailable},
		{"nor one given as a date", []reply{date}, 1, llm.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub, srv := newStub(t, tc.replies...)
			sess, _ := provider(t, srv.URL, func(o *Options) { o.MaxRetries = 0 }).NewSession("s", nil)
			sess.AddUser("q")
			start := time.Now()
			if _, err := sess.Step(context.Background(), nil, nil); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if n := stub.requests(); n != tc.requests || time.Since(start) > 5*time.Second {
				t.Errorf("%d requests in %s, want %d", n, time.Since(start), tc.requests)
			}
		})
	}
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

// Timeouts below the turn's own look like context errors, but they are the
// provider's failure: another one can still answer.
func TestProviderTimeoutsFailOver(t *testing.T) {
	step := func(t *testing.T, url string, mod func(*Options)) {
		t.Helper()
		sess, _ := provider(t, url, mod).NewSession("s", nil)
		sess.AddUser("q")
		before, _ := sess.Native()
		start := time.Now()
		_, err := sess.Step(context.Background(), nil, nil)
		if !llm.Failover(err) || time.Since(start) > 5*time.Second {
			t.Errorf("err = %v after %s, want a failover", err, time.Since(start))
		}
		if after, _ := sess.Native(); string(after) != string(before) {
			t.Error("a failed step changed the transcript")
		}
	}
	t.Run("dial", func(t *testing.T) {
		step(t, "http://127.0.0.1:1", func(o *Options) {
			o.HTTPClient = &http.Client{Transport: failingTransport{&net.OpError{Op: "dial", Err: context.DeadlineExceeded}}}
		})
	})
	stuck := sse(textBlock(0, "Let me"))
	stuck.hang = true
	_, srv := newStub(t, stuck)
	t.Run("a stream that stalls", func(t *testing.T) {
		step(t, srv.URL, func(o *Options) { o.StepTimeout = 100 * time.Millisecond })
	})
}

func TestBrokenStreamsFailOver(t *testing.T) {
	for name, rep := range map[string]reply{
		"error event": sse(textBlock(0, "Let me"), event("error", `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)),
		"cut short":   sse(textBlock(0, "Let me")),
	} {
		t.Run(name, func(t *testing.T) {
			_, srv := newStub(t, rep)
			sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
			sess.AddUser("q")
			before, _ := sess.Native()
			if _, err := sess.Step(context.Background(), nil, nil); !llm.Failover(err) {
				t.Errorf("err = %v, want a failover", err)
			}
			if after, _ := sess.Native(); string(after) != string(before) {
				t.Error("a failed step changed the transcript")
			}
		})
	}
}

func TestLeavingDuringTheStreamIsNotFailover(t *testing.T) {
	stuck := sse(textBlock(0, "Let me"))
	stuck.hang = true
	_, srv := newStub(t, stuck)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := sess.Step(ctx, nil, func(string) { cancel() }); !errors.Is(err, context.Canceled) || llm.Failover(err) {
		t.Errorf("err = %v", err)
	}
}

func TestCanceledIsNotFailover(t *testing.T) {
	_, srv := newStub(t, sse(textBlock(0, "x"), msgEnd("end_turn", 1)))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := sess.Step(ctx, nil, nil)
	if !errors.Is(err, context.Canceled) || llm.Failover(err) {
		t.Errorf("err = %v: a stopped turn is the client's doing, not the provider's", err)
	}
}

func TestNewValidates(t *testing.T) {
	for _, o := range []Options{
		{Model: "m"},
		{APIKey: "k"},
		{APIKey: "k", Model: "m", Thinking: "enabled"},
		{APIKey: "k", Model: "m", Effort: "extreme"},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v) accepted", o)
		}
	}
	if _, err := (&Provider{}).NewSession("s", json.RawMessage(`{"not":"an array"}`)); err == nil {
		t.Error("a malformed transcript was accepted")
	}
}
