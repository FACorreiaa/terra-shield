package chatcompletions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"shield/internal/agent/llm"
)

// The stub replays streams shaped like the SDK's own accumulator fixtures
// (chat.completion.chunk events, a usage chunk with no choices, [DONE]).
// It proves our parsing, not that OpenAI accepts what we send: that is the
// live check's job. Tests never use a real key.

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
	raws    [][]byte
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
	if !json.Valid(raw) {
		s.t.Errorf("request body is not JSON: %s", raw)
	}
	s.mu.Lock()
	s.raws = append(s.raws, raw)
	s.headers = append(s.headers, r.Header.Clone())
	if len(s.replies) == 0 {
		s.mu.Unlock()
		s.t.Errorf("unexpected request %d", len(s.raws))
		http.Error(w, "no reply", http.StatusInternalServerError)
		return
	}
	rep := s.replies[0]
	s.replies = s.replies[1:]
	s.mu.Unlock()
	if r.URL.Path != "/chat/completions" {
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

func (s *stub) requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.raws)
}

// body is request i, decoded; messages keeps each message's exact bytes.
func (s *stub) body(i int) (map[string]any, []json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i >= len(s.raws) {
		s.t.Fatalf("request %d was never made (%d made)", i, len(s.raws))
	}
	var m map[string]any
	var msgs struct {
		Messages []json.RawMessage `json:"messages"`
	}
	_ = json.Unmarshal(s.raws[i], &m)
	_ = json.Unmarshal(s.raws[i], &msgs)
	return m, msgs.Messages
}

func data(v string) string { return "data: " + v + "\n\n" }

func chunk(delta, finish string) string {
	if finish == "" {
		finish = "null"
	} else {
		finish = fmt.Sprintf("%q", finish)
	}
	return data(fmt.Sprintf(`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":%s,"logprobs":null,"finish_reason":%s}],"usage":null}`, delta, finish))
}

func role() string { return chunk(`{"role":"assistant","content":"","refusal":null}`, "") }

func text(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		c, _ := json.Marshal(p)
		b.WriteString(chunk(`{"content":`+string(c)+`}`, ""))
	}
	return b.String()
}

// call streams one tool call: the id, type and name first, then its
// arguments in pieces.
func call(index int, id string, argParts ...string) string {
	s := chunk(fmt.Sprintf(`{"tool_calls":[{"index":%d,"id":%q,"type":"function","function":{"name":"search_events","arguments":""}}]}`, index, id), "")
	for _, a := range argParts {
		c, _ := json.Marshal(a)
		s += chunk(fmt.Sprintf(`{"tool_calls":[{"index":%d,"function":{"arguments":%s}}]}`, index, c), "")
	}
	return s
}

func finish(reason string) string { return chunk(`{}`, reason) }

const usageChunk = `{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[],"usage":{"prompt_tokens":1200,"completion_tokens":40,"total_tokens":1240,"prompt_tokens_details":{"cached_tokens":900,"cache_write_tokens":200,"audio_tokens":0},"completion_tokens_details":{"reasoning_tokens":10}}}`

func sse(parts ...string) reply {
	return reply{status: http.StatusOK, body: role() + strings.Join(parts, "") + data(usageChunk) + data("[DONE]")}
}

func apiError(status int, typ, code, msg string) reply {
	return reply{status: status, body: fmt.Sprintf(`{"error":{"message":%q,"type":%q,"param":null,"code":%q}}`, msg, typ, code)}
}

func provider(t *testing.T, url string, mod func(*Options)) *Provider {
	t.Helper()
	o := Options{APIKey: "test-key", BaseURL: url, Model: "gpt-test", MaxRetries: -1}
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

func TestRequestShape(t *testing.T) {
	stub, srv := newStub(t, sse(text("Hi."), finish("stop")))
	sess, err := provider(t, srv.URL, nil).NewSession("You are Ask.", nil)
	if err != nil {
		t.Fatal(err)
	}
	sess.AddUser("hello")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := stub.body(0)

	for _, k := range []string{"temperature", "top_p", "frequency_penalty", "presence_penalty", "seed", "logit_bias", "tool_choice", "max_tokens", "n", "reasoning_effort"} {
		if _, ok := b[k]; ok {
			t.Errorf("request sends %q", k)
		}
	}
	if b["model"] != "gpt-test" || b["stream"] != true || b["max_completion_tokens"] != float64(defaultMaxTokens) {
		t.Errorf("model/stream/max_completion_tokens = %v/%v/%v", b["model"], b["stream"], b["max_completion_tokens"])
	}
	if so, _ := b["stream_options"].(map[string]any); so["include_usage"] != true {
		t.Errorf("stream_options = %v: usage comes only when asked for", b["stream_options"])
	}
	msgs, _ := b["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", msgs)
	}
	if m, _ := msgs[0].(map[string]any); m["role"] != "system" || m["content"] != "You are Ask." {
		t.Errorf("first message = %v, want the system prompt", m)
	}
	if m, _ := msgs[1].(map[string]any); m["role"] != "user" || m["content"] != "hello" {
		t.Errorf("last message = %v", m)
	}

	tools, _ := b["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", b["tools"])
	}
	tool, _ := tools[0].(map[string]any)
	fn, _ := tool["function"].(map[string]any)
	if tool["type"] != "function" || fn["name"] != "search_events" || fn["strict"] != true || fn["description"] != "Search events." {
		t.Errorf("tool = %v: want a strict function", tool)
	}
	schema, _ := fn["parameters"].(map[string]any)
	if req, _ := schema["required"].([]any); len(req) != 3 || schema["additionalProperties"] != false {
		t.Errorf("parameters = %v: strict wants every property required and a closed object", schema)
	}
	props, _ := schema["properties"].(map[string]any)
	if limit, _ := props["limit"].(map[string]any); limit["anyOf"] == nil {
		t.Errorf("limit = %v: an optional property is nullable", limit)
	}

	stub.mu.Lock()
	h := stub.headers[0]
	stub.mu.Unlock()
	if h.Get("Authorization") != "Bearer test-key" {
		t.Errorf("authorization %q", h.Get("Authorization"))
	}
}

func TestReasoningEffortWhenSet(t *testing.T) {
	stub, srv := newStub(t, sse(text("Hi."), finish("stop")))
	sess, _ := provider(t, srv.URL, func(o *Options) { o.ReasoningEffort = "low" }).NewSession("s", nil)
	sess.AddUser("hello")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := stub.body(0); b["reasoning_effort"] != "low" {
		t.Errorf("reasoning_effort = %v", b["reasoning_effort"])
	}
	if b, _ := stub.body(0); b["tools"] != nil {
		t.Error("tools sent with none offered")
	}
}

func TestToolStepReplaysTranscriptExactly(t *testing.T) {
	stub, srv := newStub(t,
		sse(text("Let me ", "check."), call(0, "call_1", `{"query":"q","types":["earth`, `quake"],"limit":null}`), finish("tool_calls")),
		sse(text("USGS reports one."), finish("stop")),
		sse(text("Still one."), finish("stop")),
	)
	p := provider(t, srv.URL, nil)
	sess, _ := p.NewSession("s", nil)
	sess.AddUser("quakes?")

	var streamed strings.Builder
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, func(d string) { streamed.WriteString(d) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Stop != llm.StopToolUse || res.Text != "Let me check." || streamed.String() != "Let me check." {
		t.Errorf("res = %+v, streamed %q", res, streamed.String())
	}
	if len(res.Calls) != 1 || res.Calls[0].ID != "call_1" || res.Calls[0].Name != "search_events" ||
		string(res.Calls[0].Input) != `{"query":"q","types":["earthquake"],"limit":null}` {
		t.Fatalf("calls = %+v", res.Calls)
	}
	// prompt_tokens counts the cached reads and the cache writes too.
	if res.Usage != (llm.Usage{InputTokens: 100, OutputTokens: 40, CacheReadTokens: 900, CacheWriteTokens: 200}) {
		t.Errorf("usage = %+v", res.Usage)
	}

	sess.AddToolResults([]llm.ToolResult{{CallID: "call_1", Name: "search_events", Content: `{"events":[]}`}}, "Answer now.")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	_, first := stub.body(0)
	b, second := stub.body(1)
	samePrefix(t, first, second)
	var roles []string
	for _, m := range b["messages"].([]any) {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	if got := strings.Join(roles, " "); got != "system user assistant tool user" {
		t.Errorf("roles = %s", got)
	}
	var assistant struct {
		Content   string `json:"content"`
		ToolCalls []struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Function struct{ Name, Arguments string }
		} `json:"tool_calls"`
	}
	_ = json.Unmarshal(second[2], &assistant)
	if assistant.Content != "Let me check." || len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].ID != "call_1" ||
		assistant.ToolCalls[0].Type != "function" || assistant.ToolCalls[0].Function.Arguments != `{"query":"q","types":["earthquake"],"limit":null}` {
		t.Errorf("assistant message = %s", second[2])
	}
	var tool struct {
		Role, Content string
		ToolCallID    string `json:"tool_call_id"`
	}
	_ = json.Unmarshal(second[3], &tool)
	if tool.ToolCallID != "call_1" || tool.Content != `{"events":[]}` {
		t.Errorf("tool message = %s", second[3])
	}

	// A resumed session sends the same bytes: the cached prefix holds.
	native, err := sess.Native()
	if err != nil {
		t.Fatal(err)
	}
	next, err := p.NewSession("s", native)
	if err != nil {
		t.Fatal(err)
	}
	next.AddUser("and now?")
	if _, err := next.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	_, third := stub.body(2)
	samePrefix(t, second, third)
	if len(third) != len(second)+2 {
		t.Errorf("third request has %d messages, want %d", len(third), len(second)+2)
	}
}

func samePrefix(t *testing.T, before, after []json.RawMessage) {
	t.Helper()
	if len(after) < len(before) {
		t.Fatalf("%d messages after, %d before", len(after), len(before))
	}
	for i := range before {
		if !bytes.Equal(before[i], after[i]) {
			t.Errorf("message %d changed:\n%s\n%s", i, before[i], after[i])
		}
	}
}

func TestFinishReasons(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply reply
		want  error
		stop  llm.Stop
	}{
		{"stop", sse(text("Done."), finish("stop")), nil, llm.StopDone},
		{"stop with a call still runs it", sse(call(0, "call_1", `{}`), finish("stop")), nil, llm.StopToolUse},
		{"tool calls", sse(call(0, "call_1", `{}`), finish("tool_calls")), nil, llm.StopToolUse},
		{"length with text keeps the answer", sse(text("Partial"), finish("length")), nil, llm.StopDone},
		{"length spent reasoning", sse(finish("length")), llm.ErrTruncated, ""},
		{"length mid tool call", sse(call(0, "call_1", `{"query":`), finish("length")), llm.ErrTruncated, ""},
		{"length mid tool call after text", sse(text("Let me check."), call(0, "call_1", `{"query":`), finish("length")), llm.ErrTruncated, ""},
		{"content filter", sse(text("x"), finish("content_filter")), llm.ErrRefused, ""},
		{"refusal", sse(chunk(`{"refusal":"I can't help with that."}`, ""), finish("stop")), llm.ErrRefused, ""},
		{"unknown reason", sse(text("x"), finish("pause")), llm.ErrUnavailable, ""},
		{"no finish reason", sse(text("x")), llm.ErrUnavailable, ""},
		{"no choice at all", reply{status: http.StatusOK, body: data(usageChunk) + data("[DONE]")}, llm.ErrUnavailable, ""},
		{"a call without a name", sse(chunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"arguments":"{}"}}]}`, ""), finish("tool_calls")), llm.ErrUnavailable, ""},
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
				if res.Usage.InputTokens != 100 || res.Usage.CacheWriteTokens != 200 {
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

// Parallel calls arrive interleaved by index; each keeps its own id and
// arguments, in order, and each is answered by its own tool message.
func TestParallelCalls(t *testing.T) {
	interleaved := chunk(`{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"search_events","arguments":""}}]}`, "") +
		chunk(`{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"search_events","arguments":""}}]}`, "") +
		chunk(`{"tool_calls":[{"index":1,"function":{"arguments":"{\"query\":\"b\"}"}}]}`, "") +
		chunk(`{"tool_calls":[{"index":0,"function":{"arguments":"{\"query\":\"a\"}"}}]}`, "")
	stub, srv := newStub(t,
		sse(interleaved, finish("tool_calls")),
		sse(call(0, "call_c", `{"query":"c"}`), call(1, "call_d", `{"query":"d"}`), finish("tool_calls")),
		sse(text("Done."), finish("stop")),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	for step, want := range [][2]string{{"call_a:a", "call_b:b"}, {"call_c:c", "call_d:d"}} {
		res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
		if err != nil || len(res.Calls) != 2 {
			t.Fatalf("step %d: %+v, %v", step, res, err)
		}
		var results []llm.ToolResult
		for i, c := range res.Calls {
			var in struct{ Query string }
			_ = json.Unmarshal(c.Input, &in)
			if got := c.ID + ":" + in.Query; got != want[i] {
				t.Errorf("step %d call %d = %s, want %s", step, i, got, want[i])
			}
			results = append(results, llm.ToolResult{CallID: c.ID, Content: `{}`})
		}
		sess.AddToolResults(results, "")
	}
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	_, msgs := stub.body(2)
	var ids []string
	for _, m := range msgs {
		var v struct {
			ToolCallID string `json:"tool_call_id"`
		}
		_ = json.Unmarshal(m, &v)
		if v.ToolCallID != "" {
			ids = append(ids, v.ToolCallID)
		}
	}
	if got := strings.Join(ids, ","); got != "call_a,call_b,call_c,call_d" {
		t.Errorf("tool messages answer %s", got)
	}
}

// Arguments that are not JSON go to the tools as they came (the tools
// answer with an error), and the transcript stays valid: arguments are a
// string on the wire.
func TestBrokenArgumentsPassThrough(t *testing.T) {
	_, srv := newStub(t, sse(call(0, "call_1", `{"query":`), finish("tool_calls")))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil || len(res.Calls) != 1 || string(res.Calls[0].Input) != `{"query":` {
		t.Fatalf("%+v, %v", res, err)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: "call_1", Content: `{"error":"bad input"}`, IsError: true}}, "")
	if native, err := sess.Native(); err != nil || !json.Valid(native) {
		t.Errorf("transcript %s, %v", native, err)
	}
}

func TestACallWithoutArgumentsGetsAnEmptyObject(t *testing.T) {
	_, srv := newStub(t, sse(call(0, "call_1"), finish("tool_calls")))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil || len(res.Calls) != 1 || string(res.Calls[0].Input) != "{}" {
		t.Errorf("%+v, %v", res, err)
	}
}

// Only the first choice is the answer: n is never sent, but a compatible
// endpoint could send more.
func TestOnlyTheFirstChoiceStreams(t *testing.T) {
	other := data(`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":1,"delta":{"content":"other"},"finish_reason":null}]}`)
	_, srv := newStub(t, sse(text("Hi."), other, finish("stop")))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	var streamed strings.Builder
	res, err := sess.Step(context.Background(), nil, func(d string) { streamed.WriteString(d) })
	if err != nil || res.Text != "Hi." || streamed.String() != "Hi." {
		t.Errorf("%+v, %v, streamed %q", res, err, streamed.String())
	}
}

func TestErrorClasses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reply    reply
		want     error
		failover bool
	}{
		{"server error", apiError(500, "server_error", "", "Internal"), llm.ErrUnavailable, true},
		{"overloaded", apiError(503, "server_error", "", "Overloaded"), llm.ErrUnavailable, true},
		{"rate limited", apiError(429, "requests", "rate_limit_exceeded", "Slow down"), llm.ErrUnavailable, true},
		{"bad key", apiError(401, "invalid_request_error", "invalid_api_key", "Incorrect API key"), llm.ErrUnavailable, true},
		{"retired model", apiError(404, "invalid_request_error", "model_not_found", "The model does not exist"), llm.ErrUnavailable, true},
		{"quota", apiError(429, "insufficient_quota", "insufficient_quota", "You exceeded your current quota"), llm.ErrOutOfCredits, true},
		{"quota by code", apiError(429, "invalid_request_error", "insufficient_quota", "You exceeded your current quota"), llm.ErrOutOfCredits, true},
		{"quota by type", apiError(429, "insufficient_quota", "", "You exceeded your current quota"), llm.ErrOutOfCredits, true},
		{"context", apiError(400, "invalid_request_error", "context_length_exceeded", "This model's maximum context length is"), llm.ErrTruncated, true},
		{"bad request", apiError(400, "invalid_request_error", "unsupported_parameter", "temperature is not supported"), nil, false},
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

// A reply with nothing in it adds nothing; the next request is still a
// valid conversation.
func TestSilentEndKeepsTheTranscriptValid(t *testing.T) {
	stub, srv := newStub(t,
		sse(call(0, "call_1", `{}`), finish("tool_calls")),
		sse(text(" "), finish("stop")),
		sse(text("Hello."), finish("stop")),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("zoom to Lisbon")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: "call_1", Content: `{}`}}, "")
	before, _ := sess.Native()
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil || res.Stop != llm.StopDone || res.Text != "" {
		t.Fatalf("%+v, %v", res, err)
	}
	if after, _ := sess.Native(); string(after) != string(before) {
		t.Errorf("an empty reply was stored: %s", after)
	}
	sess.AddUser("Please answer the question now.")
	if res, err := sess.Step(context.Background(), nil, nil); err != nil || res.Text != "Hello." {
		t.Fatalf("%+v, %v", res, err)
	}
	b, _ := stub.body(2)
	var roles []string
	for _, m := range b["messages"].([]any) {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	if got := strings.Join(roles, " "); got != "system user assistant tool user" {
		t.Errorf("roles = %s", got)
	}
}

func TestRetries(t *testing.T) {
	busy := apiError(503, "server_error", "", "Overloaded")
	soon, late, date := busy, busy, busy
	soon.retryAfter, late.retryAfter, date.retryAfter = "0", "60", time.Now().Add(time.Minute).UTC().Format(time.RFC1123)
	ok := sse(text("Hi."), finish("stop"))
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

func TestAStalledStreamFailsOver(t *testing.T) {
	stuck := reply{status: http.StatusOK, body: role() + text("Let me"), hang: true}
	_, srv := newStub(t, stuck)
	sess, _ := provider(t, srv.URL, func(o *Options) { o.StepTimeout = 100 * time.Millisecond }).NewSession("s", nil)
	sess.AddUser("q")
	before, _ := sess.Native()
	start := time.Now()
	if _, err := sess.Step(context.Background(), nil, nil); !llm.Failover(err) || time.Since(start) > 5*time.Second {
		t.Errorf("err = %v after %s, want a failover", err, time.Since(start))
	}
	if after, _ := sess.Native(); string(after) != string(before) {
		t.Error("a failed step changed the transcript")
	}
}

func TestBrokenStreamsFailOver(t *testing.T) {
	for name, rep := range map[string]reply{
		"cut short": {status: http.StatusOK, body: role() + text("Let me")},
		"another reply's chunk": {status: http.StatusOK, body: role() + text("Let me") +
			data(`{"id":"chatcmpl-2","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"content":"x"},"finish_reason":null}]}`) + finish("stop") + data("[DONE]")},
		"bad chunk":  {status: http.StatusOK, body: role() + data(`{"choices":[`) + data("[DONE]")},
		"error data": {status: http.StatusOK, body: role() + data(`{"error":{"message":"Overloaded","type":"server_error","code":null}}`)},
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

func TestLeavingIsNotFailover(t *testing.T) {
	stuck := reply{status: http.StatusOK, body: role() + text("Let me"), hang: true}
	_, srv := newStub(t, stuck)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := sess.Step(ctx, nil, func(string) { cancel() }); !errors.Is(err, context.Canceled) || llm.Failover(err) {
		t.Errorf("err = %v: a stopped turn is the client's doing", err)
	}
}

func TestNewValidates(t *testing.T) {
	for _, o := range []Options{
		{Model: "m"},
		{APIKey: "k"},
		{APIKey: "k", Model: "m", ReasoningEffort: "extreme"},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v) accepted", o)
		}
	}
	if _, err := (&Provider{}).NewSession("s", json.RawMessage(`{"not":"an array"}`)); err == nil {
		t.Error("a malformed transcript was accepted")
	}
	sess, _ := (&Provider{}).NewSession("s", nil)
	if n, _ := sess.Native(); string(n) != "[]" {
		t.Errorf("empty transcript = %s", n)
	}
}
