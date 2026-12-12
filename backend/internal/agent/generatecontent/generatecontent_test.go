package generatecontent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"shield/internal/agent/llm"
)

// The stub replays streamGenerateContent SSE shaped like the API
// reference's GenerateContentResponse. It proves our parsing and replay,
// not that Gemini accepts what we send. Tests never use a real key.

type reply struct {
	status int
	body   string // SSE when status is 200, a JSON error otherwise
	hang   bool   // after the body, keep the stream open
}

type stub struct {
	t       *testing.T
	mu      sync.Mutex
	replies []reply
	raws    [][]byte
	reqs    []*http.Request
}

func newStub(t *testing.T, replies ...reply) (*stub, *httptest.Server) {
	t.Helper()
	// The SDK reads these when the config leaves a field empty; none may
	// leak into a test.
	for _, k := range []string{"GOOGLE_API_KEY", "GEMINI_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE", "GOOGLE_GEMINI_BASE_URL", "GOOGLE_VERTEX_BASE_URL", "GOOGLE_GENAI_API_VERSION", "GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_LOCATION", "GOOGLE_CLOUD_REGION"} {
		t.Setenv(k, "")
	}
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
	s.reqs = append(s.reqs, r.Clone(context.Background()))
	if len(s.replies) == 0 {
		s.mu.Unlock()
		s.t.Errorf("unexpected request %d", len(s.raws))
		http.Error(w, "no reply", http.StatusInternalServerError)
		return
	}
	rep := s.replies[0]
	s.replies = s.replies[1:]
	s.mu.Unlock()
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

type request struct {
	Contents []struct {
		Role  string            `json:"role"`
		Parts []json.RawMessage `json:"parts"`
	} `json:"contents"`
}

func (s *stub) body(i int) (map[string]any, request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i >= len(s.raws) {
		s.t.Fatalf("request %d was never made (%d made)", i, len(s.raws))
	}
	var m map[string]any
	var r request
	_ = json.Unmarshal(s.raws[i], &m)
	_ = json.Unmarshal(s.raws[i], &r)
	return m, r
}

func data(v string) string { return "data: " + v + "\r\n\r\n" }

// chunk is one streamed response carrying parts; finish may be empty.
func chunk(finish string, parts ...string) string {
	f := ""
	if finish != "" {
		f = fmt.Sprintf(`,"finishReason":%q`, finish)
	}
	return data(fmt.Sprintf(`{"candidates":[{"content":{"role":"model","parts":[%s]},"index":0%s}],"modelVersion":"gemini-test"}`, strings.Join(parts, ","), f))
}

func text(t string) string {
	b, _ := json.Marshal(t)
	return `{"text":` + string(b) + `}`
}

func sig(name string) string { return base64.StdEncoding.EncodeToString([]byte("sig-" + name)) }

func signedText(t, signature string) string {
	b, _ := json.Marshal(t)
	return fmt.Sprintf(`{"text":%s,"thoughtSignature":%q}`, b, signature)
}

func call(id, args, signature string) string {
	s := `{"functionCall":{"name":"search_events","args":` + args
	if id != "" {
		s += fmt.Sprintf(`,"id":%q`, id)
	}
	s += "}"
	if signature != "" {
		s += fmt.Sprintf(`,"thoughtSignature":%q`, signature)
	}
	return s + "}"
}

const usageChunk = `{"candidates":[{"content":{"role":"model","parts":[]},"index":0}],"usageMetadata":{"promptTokenCount":1200,"candidatesTokenCount":40,"cachedContentTokenCount":900,"thoughtsTokenCount":10,"totalTokenCount":1250}}`

func sse(chunks ...string) reply {
	return reply{status: http.StatusOK, body: strings.Join(chunks, "") + data(usageChunk)}
}

func apiError(status int, code, msg, reason string) reply {
	details := ""
	if reason != "" {
		details = fmt.Sprintf(`,"details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":%q,"domain":"googleapis.com"}]`, reason)
	}
	return reply{status: status, body: fmt.Sprintf(`{"error":{"code":%d,"message":%q,"status":%q%s}}`, status, msg, code, details)}
}

func provider(t *testing.T, url string, mod func(*Options)) *Provider {
	t.Helper()
	o := Options{APIKey: "test-key", BaseURL: url, Model: "gemini-test", MaxRetries: -1}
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
	stub, srv := newStub(t, sse(chunk("STOP", text("Hi."))))
	sess, err := provider(t, srv.URL, func(o *Options) { o.ThinkingLevel = "medium" }).NewSession("You are Ask.", nil)
	if err != nil {
		t.Fatal(err)
	}
	sess.AddUser("hello")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	b, r := stub.body(0)
	stub.mu.Lock()
	req := stub.reqs[0]
	stub.mu.Unlock()
	if !strings.HasPrefix(req.URL.Path, "/v1beta/models/gemini-test:streamGenerateContent") || req.URL.Query().Get("alt") != "sse" {
		t.Errorf("url = %s", req.URL)
	}
	if req.Header.Get("x-goog-api-key") != "test-key" || strings.Contains(req.URL.String(), "test-key") {
		t.Errorf("the key must travel in the header only: %s", req.URL)
	}

	gen, _ := b["generationConfig"].(map[string]any)
	for _, k := range []string{"temperature", "topP", "topK", "candidateCount", "presencePenalty", "frequencyPenalty", "seed", "stopSequences"} {
		if _, ok := gen[k]; ok {
			t.Errorf("request sends %q", k)
		}
	}
	for _, k := range []string{"toolConfig", "cachedContent", "store"} {
		if _, ok := b[k]; ok {
			t.Errorf("request sends %q", k)
		}
	}
	if gen["maxOutputTokens"] != float64(defaultMaxTokens) {
		t.Errorf("generationConfig = %v", gen)
	}
	if th, _ := gen["thinkingConfig"].(map[string]any); th["thinkingLevel"] != "MEDIUM" {
		t.Errorf("thinkingConfig = %v", gen["thinkingConfig"])
	}
	sys, _ := b["systemInstruction"].(map[string]any)
	if parts, _ := sys["parts"].([]any); len(parts) != 1 || parts[0].(map[string]any)["text"] != "You are Ask." {
		t.Errorf("systemInstruction = %v", b["systemInstruction"])
	}
	if len(r.Contents) != 1 || r.Contents[0].Role != "user" {
		t.Errorf("contents = %+v: the system prompt is not a turn, and the last turn is the user's", r.Contents)
	}
	tools, _ := b["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v", b["tools"])
	}
	decls, _ := tools[0].(map[string]any)["functionDeclarations"].([]any)
	if len(decls) != 1 {
		t.Fatalf("functionDeclarations = %v", tools[0])
	}
	decl, _ := decls[0].(map[string]any)
	schema, _ := decl["parametersJsonSchema"].(map[string]any)
	if decl["name"] != "search_events" || decl["description"] != "Search events." || schema["type"] != "object" {
		t.Errorf("declaration = %v", decl)
	}
	if req, _ := schema["required"].([]any); len(req) != 1 || req[0] != "query" {
		t.Errorf("required = %v: optional parameters are left out, not nullable", schema["required"])
	}
	if raw, _ := json.Marshal(schema); strings.Contains(string(raw), "anyOf") {
		t.Errorf("schema has anyOf: %s", raw)
	}
}

func TestNoThinkingLevelUnlessSet(t *testing.T) {
	stub, srv := newStub(t, sse(chunk("STOP", text("Hi."))))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("hello")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := stub.body(0)
	if gen, _ := b["generationConfig"].(map[string]any); gen["thinkingConfig"] != nil {
		t.Errorf("thinkingConfig = %v", gen["thinkingConfig"])
	}
	if b["tools"] != nil {
		t.Error("tools sent with none offered")
	}
}

// Text streams as it comes and is kept as one part; the signature on the
// last, empty part stays its own part.
func TestTextAndTrailingSignature(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("", text("USGS ")), chunk("", text("reports one.")), chunk("STOP", signedText("", sig("end")))),
		sse(chunk("STOP", text("Still one."))),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("quakes?")
	var streamed strings.Builder
	res, err := sess.Step(context.Background(), nil, func(d string) { streamed.WriteString(d) })
	if err != nil || res.Text != "USGS reports one." || streamed.String() != "USGS reports one." || res.Stop != llm.StopDone {
		t.Fatalf("%+v, %v, streamed %q", res, err, streamed.String())
	}
	if res.Usage != (llm.Usage{InputTokens: 300, OutputTokens: 50, CacheReadTokens: 900}) {
		t.Errorf("usage = %+v: cached is part of the prompt, thinking is output", res.Usage)
	}
	sess.AddUser("and now?")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	_, r := stub.body(1)
	if len(r.Contents) != 3 || r.Contents[1].Role != "model" || len(r.Contents[1].Parts) != 2 {
		t.Fatalf("contents = %+v", r.Contents)
	}
	if got := string(r.Contents[1].Parts[0]); got != `{"text":"USGS reports one."}` {
		t.Errorf("text part = %s", got)
	}
	var p struct {
		Text             *string `json:"text"`
		ThoughtSignature string  `json:"thoughtSignature"`
	}
	_ = json.Unmarshal(r.Contents[1].Parts[1], &p)
	if p.ThoughtSignature != sig("end") || p.Text == nil {
		t.Errorf("signature part = %s: replayed as received, with its empty text", r.Contents[1].Parts[1])
	}
}

// Sequential steps: each step's call carries its signature, and every one
// goes back, on the same part, in every later request of the turn, also
// after a resume.
func TestSignaturesReplayAcrossSteps(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("STOP", call("", `{"query":"a"}`, sig("A")))),
		sse(chunk("STOP", call("", `{"query":"b"}`, sig("B")))),
		sse(chunk("STOP", text("Done."))),
		sse(chunk("STOP", text("Again."))),
	)
	p := provider(t, srv.URL, nil)
	sess, _ := p.NewSession("s", nil)
	sess.AddUser("q")
	for step, q := range []string{"a", "b"} {
		res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
		if err != nil || res.Stop != llm.StopToolUse || len(res.Calls) != 1 || string(res.Calls[0].Input) != `{"query":"`+q+`"}` || res.Calls[0].ID == "" {
			t.Fatalf("step %d: %+v, %v", step, res, err)
		}
		note := ""
		if step == 1 {
			note = "Answer now."
		}
		sess.AddToolResults([]llm.ToolResult{{CallID: res.Calls[0].ID, Name: "search_events", Content: `{"events":[]}`}}, note)
	}
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	_, r := stub.body(2)
	var roles []string
	for _, c := range r.Contents {
		roles = append(roles, c.Role)
	}
	if got := strings.Join(roles, " "); got != "user model user model user" {
		t.Fatalf("roles = %s", got)
	}
	for i, want := range map[int]string{1: sig("A"), 3: sig("B")} {
		var part struct {
			FunctionCall     map[string]any `json:"functionCall"`
			ThoughtSignature string         `json:"thoughtSignature"`
		}
		_ = json.Unmarshal(r.Contents[i].Parts[0], &part)
		if part.ThoughtSignature != want || part.FunctionCall == nil {
			t.Errorf("content %d = %s, want the call with its signature", i, r.Contents[i].Parts[0])
		}
		if _, ok := part.FunctionCall["id"]; ok {
			t.Errorf("content %d: an id Gemini never sent was echoed: %s", i, r.Contents[i].Parts[0])
		}
	}
	var resp struct {
		FunctionResponse struct {
			Name     string         `json:"name"`
			ID       string         `json:"id"`
			Response map[string]any `json:"response"`
		} `json:"functionResponse"`
	}
	_ = json.Unmarshal(r.Contents[4].Parts[0], &resp)
	if resp.FunctionResponse.Name != "search_events" || resp.FunctionResponse.ID != "" || resp.FunctionResponse.Response["events"] == nil {
		t.Errorf("function response = %s", r.Contents[4].Parts[0])
	}
	if len(r.Contents[4].Parts) != 2 || string(r.Contents[4].Parts[1]) != `{"text":"Answer now."}` {
		t.Errorf("the note = %v: text in the same user turn, after the responses", r.Contents[4].Parts)
	}

	native, err := sess.Native()
	if err != nil {
		t.Fatal(err)
	}
	next, err := p.NewSession("s", native)
	if err != nil {
		t.Fatal(err)
	}
	next.AddUser("again?")
	if _, err := next.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	_, resumed := stub.body(3)
	for i := range r.Contents {
		for j := range r.Contents[i].Parts {
			if string(resumed.Contents[i].Parts[j]) != string(r.Contents[i].Parts[j]) {
				t.Errorf("after a resume, content %d part %d = %s, was %s", i, j, resumed.Contents[i].Parts[j], r.Contents[i].Parts[j])
			}
		}
	}
}

// Parallel calls: the signature is on the first call only, and the
// responses follow all the calls, in order, each with its call's id.
func TestParallelCalls(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("", call("c1", `{"query":"Paris"}`, sig("P"))), chunk("STOP", call("c2", `{"query":"London"}`, ""))),
		sse(chunk("STOP", text("Both quiet."))),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil || len(res.Calls) != 2 || res.Calls[0].ID != "c1" || res.Calls[1].ID != "c2" {
		t.Fatalf("%+v, %v", res, err)
	}
	// Results in another order still answer in call order.
	sess.AddToolResults([]llm.ToolResult{
		{CallID: "c2", Content: `{"temp":"12C"}`},
		{CallID: "c1", Content: `[1,2]`},
	}, "")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	_, r := stub.body(1)
	if len(r.Contents) != 3 || len(r.Contents[1].Parts) != 2 || len(r.Contents[2].Parts) != 2 {
		t.Fatalf("contents = %+v", r.Contents)
	}
	if !strings.Contains(string(r.Contents[1].Parts[0]), sig("P")) || strings.Contains(string(r.Contents[1].Parts[1]), "thoughtSignature") {
		t.Errorf("calls = %s, %s", r.Contents[1].Parts[0], r.Contents[1].Parts[1])
	}
	for i, want := range []string{`"id":"c1"`, `"id":"c2"`} {
		if !strings.Contains(string(r.Contents[2].Parts[i]), want) {
			t.Errorf("response %d = %s, want %s", i, r.Contents[2].Parts[i], want)
		}
	}
	if !strings.Contains(string(r.Contents[2].Parts[0]), `"response":{"result":[1,2]}`) {
		t.Errorf("a non-object result is wrapped: %s", r.Contents[2].Parts[0])
	}
}

// Without a base URL, the request goes to the Gemini API's host whatever
// the environment says. Nothing leaves the machine: the transport records
// the request and fails it.
type recordingTransport struct{ host, key chan string }

func (r recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.host <- req.URL.Host
	r.key <- req.Header.Get("x-goog-api-key")
	return nil, errors.New("offline")
}

func TestTheHostIsTheGeminiAPIs(t *testing.T) {
	newStub(t) // clears the SDK's variables
	// Set, even empty, GOOGLE_GENAI_USE_ENTERPRISE wins over the Vertex
	// switch: it must be absent for the switch to count.
	t.Setenv("GOOGLE_GENAI_USE_ENTERPRISE", "")
	if err := os.Unsetenv("GOOGLE_GENAI_USE_ENTERPRISE"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "true")
	t.Setenv("GOOGLE_CLOUD_LOCATION", "us-central1")
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "https://elsewhere.example/")
	t.Setenv("GOOGLE_API_KEY", "other-key")
	rec := recordingTransport{host: make(chan string, 1), key: make(chan string, 1)}
	sess, _ := provider(t, "", func(o *Options) { o.HTTPClient = &http.Client{Transport: rec} }).NewSession("s", nil)
	sess.AddUser("q")
	if _, err := sess.Step(context.Background(), nil, nil); !llm.Failover(err) {
		t.Errorf("err = %v", err)
	}
	if host, key := <-rec.host, <-rec.key; host != "generativelanguage.googleapis.com" || key != "test-key" {
		t.Errorf("host = %s, key = %q", host, key)
	}
}

// usageMetadata is a running total: the last one is the step's.
func TestUsageIsTheLastTotal(t *testing.T) {
	early := data(`{"candidates":[{"content":{"role":"model","parts":[{"text":"Hi"}]},"index":0}],"usageMetadata":{"promptTokenCount":1200,"candidatesTokenCount":1,"cachedContentTokenCount":900}}`)
	_, srv := newStub(t, sse(early, chunk("STOP", text("."))))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	res, err := sess.Step(context.Background(), nil, nil)
	if err != nil || res.Usage != (llm.Usage{InputTokens: 300, OutputTokens: 50, CacheReadTokens: 900}) {
		t.Errorf("%+v, %v", res.Usage, err)
	}
}

// The stream often ends with an empty, unsigned text part. It is not
// kept: replayed, an empty part would be an invalid request.
func TestEmptyPartsAreDropped(t *testing.T) {
	stub, srv := newStub(t, sse(chunk("", text("Hi.")), chunk("STOP", text(""))), sse(chunk("STOP", text("ok"))))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	if res, err := sess.Step(context.Background(), nil, nil); err != nil || res.Text != "Hi." {
		t.Fatalf("%+v, %v", res, err)
	}
	sess.AddUser("next")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, r := stub.body(1); len(r.Contents[1].Parts) != 1 || string(r.Contents[1].Parts[0]) != `{"text":"Hi."}` {
		t.Errorf("model turn = %s", r.Contents[1].Parts)
	}
}

// A call the loop did not answer still gets a response, so every call
// has one; a failed call's plain result goes under "error".
func TestEveryCallIsAnswered(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("STOP", call("c1", `{}`, sig("A")), call("c2", `{}`, ""))),
		sse(chunk("STOP", text("ok"))),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: "c1", Content: "too many calls", IsError: true}}, "")
	if _, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil); err != nil {
		t.Fatal(err)
	}
	_, r := stub.body(1)
	if len(r.Contents) != 3 || len(r.Contents[2].Parts) != 2 {
		t.Fatalf("contents = %+v", r.Contents)
	}
	for i, want := range []string{`"response":{"error":"too many calls"}`, `"id":"c2"`} {
		if !strings.Contains(string(r.Contents[2].Parts[i]), want) {
			t.Errorf("response %d = %s, want %s", i, r.Contents[2].Parts[i], want)
		}
	}
	if !strings.Contains(string(r.Contents[2].Parts[1]), `"error":"not run"`) {
		t.Errorf("unanswered call = %s", r.Contents[2].Parts[1])
	}
}

// A signature stays on its own part even when text follows it.
func TestSignedTextIsNotMerged(t *testing.T) {
	stub, srv := newStub(t, sse(chunk("", signedText("One", sig("one"))), chunk("STOP", text(" two"))), sse(chunk("STOP", text("ok"))))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	if res, err := sess.Step(context.Background(), nil, nil); err != nil || res.Text != "One two" {
		t.Fatalf("%+v, %v", res, err)
	}
	sess.AddUser("next")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, r := stub.body(1); len(r.Contents[1].Parts) != 2 || !strings.Contains(string(r.Contents[1].Parts[0]), sig("one")) {
		t.Errorf("model turn = %v", r.Contents[1].Parts)
	}
}

func TestFinishReasons(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply reply
		want  error
		stop  llm.Stop
	}{
		{"stop", sse(chunk("STOP", text("Done."))), nil, llm.StopDone},
		{"stop with a call", sse(chunk("STOP", call("", `{}`, sig("A")))), nil, llm.StopToolUse},
		{"max tokens with text keeps the answer", sse(chunk("MAX_TOKENS", text("Partial"))), nil, llm.StopDone},
		{"max tokens spent thinking", sse(chunk("MAX_TOKENS")), llm.ErrTruncated, ""},
		{"max tokens mid call", sse(chunk("MAX_TOKENS", text("Let me check."), call("", `{}`, sig("A")))), llm.ErrTruncated, ""},
		{"safety", sse(chunk("SAFETY", text("x"))), llm.ErrRefused, ""},
		{"prohibited", sse(chunk("PROHIBITED_CONTENT")), llm.ErrRefused, ""},
		{"prompt blocked", sse(data(`{"promptFeedback":{"blockReason":"SAFETY"}}`)), llm.ErrRefused, ""},
		{"malformed call", sse(chunk("MALFORMED_FUNCTION_CALL")), llm.ErrUnavailable, ""},
		{"missing signature", sse(chunk("MISSING_THOUGHT_SIGNATURE")), llm.ErrUnavailable, ""},
		{"continuation", sse(chunk("CONTINUATION", text("x"))), llm.ErrUnavailable, ""},
		{"no finish reason", sse(chunk("", text("x"))), llm.ErrUnavailable, ""},
		{"a call without a name", sse(chunk("STOP", `{"functionCall":{"args":{}},"thoughtSignature":"`+sig("A")+`"}`)), llm.ErrUnavailable, ""},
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
				if res.Usage.InputTokens != 300 {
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

// Thought summaries, if a model sends them, stay in the transcript but
// are never shown.
func TestThoughtsAreNotText(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("", `{"text":"Planning.","thought":true}`), chunk("STOP", text("Answer."))),
		sse(chunk("STOP", text("Next."))),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	var streamed strings.Builder
	res, err := sess.Step(context.Background(), nil, func(d string) { streamed.WriteString(d) })
	if err != nil || res.Text != "Answer." || streamed.String() != "Answer." {
		t.Fatalf("%+v, %v, streamed %q", res, err, streamed.String())
	}
	sess.AddUser("next")
	if _, err := sess.Step(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, r := stub.body(1); len(r.Contents[1].Parts) != 2 || !strings.Contains(string(r.Contents[1].Parts[0]), `"thought":true`) {
		t.Errorf("model turn = %v", r.Contents[1].Parts)
	}
}

// After its calls the model may say nothing. Nothing is kept (a model
// turn last would be a prefill), and the text the loop adds joins the
// user turn that carries the responses.
func TestSilentEndKeepsTheTranscriptValid(t *testing.T) {
	stub, srv := newStub(t,
		sse(chunk("STOP", call("", `{}`, sig("A")))),
		sse(chunk("STOP", text(" "), signedText("", sig("empty")))),
		sse(chunk("STOP", text("Hello."))),
	)
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("zoom to Lisbon")
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: res.Calls[0].ID, Content: `{}`}}, "")
	before, _ := sess.Native()
	res, err = sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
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
	_, r := stub.body(2)
	var roles []string
	for _, c := range r.Contents {
		roles = append(roles, c.Role)
	}
	if got := strings.Join(roles, " "); got != "user model user" || len(r.Contents[2].Parts) != 2 {
		t.Errorf("roles = %s, last turn = %v", got, r.Contents[len(r.Contents)-1].Parts)
	}
}

func TestErrorClasses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reply    reply
		want     error
		failover bool
	}{
		{"overloaded", apiError(503, "UNAVAILABLE", "The model is overloaded.", ""), llm.ErrUnavailable, true},
		{"internal", apiError(500, "INTERNAL", "An internal error has occurred.", ""), llm.ErrUnavailable, true},
		{"rate limited", apiError(429, "RESOURCE_EXHAUSTED", "Resource has been exhausted.", ""), llm.ErrUnavailable, true},
		{"denied", apiError(403, "PERMISSION_DENIED", "Your project has been denied access.", ""), llm.ErrUnavailable, true},
		{"retired model", apiError(404, "NOT_FOUND", "models/gemini-test is not found", ""), llm.ErrUnavailable, true},
		{"no credit", apiError(402, "RESOURCE_EXHAUSTED", "Your Prepay credit balance is depleted.", ""), llm.ErrOutOfCredits, true},
		{"billing", apiError(400, "FAILED_PRECONDITION", "Gemini API free tier is not available in your country.", ""), llm.ErrUnavailable, true},
		{"bad key", apiError(400, "INVALID_ARGUMENT", "API key not valid. Please pass a valid API key.", "API_KEY_INVALID"), llm.ErrUnavailable, true},
		{"bad request", apiError(400, "INVALID_ARGUMENT", "Invalid JSON payload received.", ""), nil, false},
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

func TestErrorInTheStreamFailsOver(t *testing.T) {
	_, srv := newStub(t, reply{status: http.StatusOK, body: chunk("", text("Let me")) + data(`{"error":{"code":503,"message":"overloaded","status":"UNAVAILABLE"}}`)})
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	before, _ := sess.Native()
	if _, err := sess.Step(context.Background(), nil, nil); !llm.Failover(err) {
		t.Errorf("err = %v, want a failover", err)
	}
	if after, _ := sess.Native(); string(after) != string(before) {
		t.Error("a failed step changed the transcript")
	}
}

func TestRetries(t *testing.T) {
	busy := apiError(503, "UNAVAILABLE", "overloaded", "")
	ok := sse(chunk("STOP", text("Hi.")))
	for _, tc := range []struct {
		name     string
		replies  []reply
		requests int
		want     error
	}{
		{"retried once", []reply{busy, ok}, 2, nil},
		{"then given up", []reply{busy, busy}, 2, llm.ErrUnavailable},
		{"a bad request is not retried", []reply{apiError(400, "INVALID_ARGUMENT", "bad", "")}, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub, srv := newStub(t, tc.replies...)
			sess, _ := provider(t, srv.URL, func(o *Options) { o.MaxRetries = 0 }).NewSession("s", nil)
			sess.AddUser("q")
			start := time.Now()
			_, err := sess.Step(context.Background(), nil, nil)
			if tc.want != nil && !errors.Is(err, tc.want) || tc.want == nil && tc.requests == 2 && err != nil {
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
		if err != nil && strings.Contains(err.Error(), "test-key") {
			t.Error("the error carries the API key")
		}
		if after, _ := sess.Native(); string(after) != string(before) {
			t.Error("a failed step changed the transcript")
		}
	}
	t.Run("dial", func(t *testing.T) {
		_, srv := newStub(t)
		step(t, srv.URL, func(o *Options) {
			o.HTTPClient = &http.Client{Transport: failingTransport{&net.OpError{Op: "dial", Err: context.DeadlineExceeded}}}
		})
	})
	t.Run("a stream that stalls", func(t *testing.T) {
		_, srv := newStub(t, reply{status: http.StatusOK, body: chunk("", text("Let me")), hang: true})
		step(t, srv.URL, func(o *Options) { o.StepTimeout = 100 * time.Millisecond })
	})
}

func TestLeavingIsNotFailover(t *testing.T) {
	_, srv := newStub(t, reply{status: http.StatusOK, body: chunk("", text("Let me")), hang: true})
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("q")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := sess.Step(ctx, nil, func(string) { cancel() }); !errors.Is(err, context.Canceled) || llm.Failover(err) {
		t.Errorf("err = %v: a stopped turn is the client's doing", err)
	}
}

func TestNewValidates(t *testing.T) {
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	for _, o := range []Options{
		{Model: "m"},
		{APIKey: "k"},
		{APIKey: "k", Model: "m", ThinkingLevel: "extreme"},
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
