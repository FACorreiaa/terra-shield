package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"shield/internal/agent/chatcompletions"
	"shield/internal/agent/generatecontent"
	"shield/internal/agent/llm"
	"shield/internal/agent/messages"
	"shield/internal/agent/messages/stub"
)

// Failover through the real adapters, each against a stub of its API:
// the error classes each adapter returns are the ones the service hands
// off on, and the conversation the next provider saves resumes on it.
// Stubs prove our side of each wire, not that a provider accepts it.

// scripted serves one canned response per request, in order, and keeps
// the request bodies.
type scripted struct {
	t         *testing.T
	mu        sync.Mutex
	responses []func(http.ResponseWriter)
	bodies    []string
}

func newScripted(t *testing.T, responses ...func(http.ResponseWriter)) (*scripted, string) {
	t.Helper()
	s := &scripted{t: t, responses: responses}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.bodies = append(s.bodies, string(b))
		if len(s.responses) == 0 {
			s.mu.Unlock()
			t.Errorf("unexpected request: %s", b)
			http.Error(w, "no response scripted", http.StatusInternalServerError)
			return
		}
		next := s.responses[0]
		s.responses = s.responses[1:]
		s.mu.Unlock()
		next(w)
	}))
	t.Cleanup(srv.Close)
	return s, srv.URL
}

func (s *scripted) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

func sseBody(lines ...string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, l := range lines {
			_, _ = io.WriteString(w, "data: "+l+"\n\n")
		}
	}
}

func jsonError(status int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Should-Retry", "false")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// geminiStep is one streamed generateContent response.
func geminiStep(finish string, parts ...string) func(http.ResponseWriter) {
	return sseBody(
		fmt.Sprintf(`{"candidates":[{"content":{"role":"model","parts":[%s]},"finishReason":%q,"index":0}]}`, strings.Join(parts, ","), finish),
		`{"candidates":[{"content":{"role":"model","parts":[]},"index":0}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10}}`,
	)
}

// openaiAnswer is one streamed Chat Completions answer.
func openaiAnswer(text string) func(http.ResponseWriter) {
	b, _ := json.Marshal(text)
	return sseBody(
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{"role":"assistant","content":`+string(b)+`},"finish_reason":null}]}`,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`,
		`[DONE]`,
	)
}

// lastConversation is the id the turn ended in: after a failover, the
// next provider's new conversation.
func lastConversation(rec *recorder) uuid.UUID {
	var id uuid.UUID
	for _, e := range rec.events {
		if e.Name == "conversation" {
			id, _ = uuid.Parse(e.Data.(map[string]string)["id"])
		}
	}
	return id
}

func anthropicStub(t *testing.T) llm.Provider {
	t.Helper()
	srv := httptest.NewServer(stub.Handler(0))
	t.Cleanup(srv.Close)
	p, err := messages.New(messages.Options{APIKey: "test-key", BaseURL: srv.URL, Model: stub.Model, MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func geminiProvider(t *testing.T, url string) llm.Provider {
	t.Helper()
	for _, k := range []string{"GOOGLE_API_KEY", "GEMINI_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GEMINI_BASE_URL", "GOOGLE_GENAI_API_VERSION"} {
		t.Setenv(k, "")
	}
	p, err := generatecontent.New(generatecontent.Options{APIKey: "test-key", BaseURL: url, Model: "gemini-test", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func openaiProvider(t *testing.T, url string) llm.Provider {
	t.Helper()
	p, err := chatcompletions.New(chatcompletions.Options{APIKey: "test-key", BaseURL: url, Model: "gpt-test", MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Anthropic is overloaded; Gemini answers after a lookup, and the next
// turn resumes Gemini's saved conversation with its thought signature.
func TestAnthropicOverloadFailsOverToGemini(t *testing.T) {
	sig := "c2lnLUE=" // base64 of "sig-A"
	gem, gemURL := newScripted(t,
		geminiStep("STOP", `{"functionCall":{"name":"search_events","args":{"types":["earthquake"]}},"thoughtSignature":"`+sig+`"}`),
		geminiStep("STOP", `{"text":"USGS reports an M 6.1 earthquake near Tokyo."}`),
		geminiStep("STOP", `{"text":"It is still the only one."}`),
	)
	store := newMemStore()
	s := newService(t, store, Config{Order: []string{"anthropic", "gemini"}}, anthropicStub(t), geminiProvider(t, gemURL))

	rec := turn(t, s, Request{Message: "error: any earthquakes?", Capabilities: allCaps})
	if got, want := rec.names(), "conversation notice conversation tool tool text done"; got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
	if d := rec.find("done"); d["provider"] != "gemini" {
		t.Errorf("done = %v", d)
	}
	if c, _ := rec.find("done")["citations"].([]any); len(c) != 1 || c[0] != eventID {
		t.Errorf("citations = %v", rec.find("done")["citations"])
	}
	id := lastConversation(rec)
	if store.convs[id].Provider != generatecontent.ID {
		t.Fatalf("saved with %q", store.convs[id].Provider)
	}

	rec = turn(t, s, Request{ConversationID: &id, Message: "still?", Capabilities: allCaps})
	if d := rec.find("done"); d["provider"] != "gemini" || rec.text() != "It is still the only one." {
		t.Fatalf("events %s, done %v, text %q", rec.names(), d, rec.text())
	}
	bodies := gem.requests()
	if len(bodies) != 3 {
		t.Fatalf("%d gemini requests", len(bodies))
	}
	var resumed struct {
		Contents []struct {
			Role  string           `json:"role"`
			Parts []map[string]any `json:"parts"`
		} `json:"contents"`
	}
	if err := json.Unmarshal([]byte(bodies[2]), &resumed); err != nil {
		t.Fatal(err)
	}
	var roles []string
	signed := false
	for _, c := range resumed.Contents {
		roles = append(roles, c.Role)
		for _, p := range c.Parts {
			if p["functionCall"] != nil && p["thoughtSignature"] == sig {
				signed = true
			}
		}
	}
	if got := strings.Join(roles, " "); got != "user model user model user" || !signed {
		t.Errorf("resumed contents: roles %s, signature replayed %v", got, signed)
	}
	if !strings.Contains(bodies[0], "error: any earthquakes?") {
		t.Errorf("the question did not reach Gemini: %s", bodies[0])
	}
}

// A Gemini finish reason that is our bug (a lost thought signature) still
// hands off, and OpenAI answers from the start of the turn.
func TestGeminiFailureFailsOverToOpenAI(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply func(http.ResponseWriter)
	}{
		{"missing signature", geminiStep("MISSING_THOUGHT_SIGNATURE")},
		{"out of credit", jsonError(http.StatusPaymentRequired, `{"error":{"code":402,"message":"Your prepayment credits are depleted.","status":"RESOURCE_EXHAUSTED"}}`)},
		{"safety", geminiStep("SAFETY")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, gemURL := newScripted(t, tc.reply)
			oai, oaiURL := newScripted(t, openaiAnswer("No active warnings in Shield's sources."))
			store := newMemStore()
			s := newService(t, store, Config{Order: []string{"gemini", "openai"}}, geminiProvider(t, gemURL), openaiProvider(t, oaiURL))
			rec := turn(t, s, Request{Message: "warnings in Lisbon?", Capabilities: allCaps})
			if got, want := rec.names(), "conversation notice conversation text done"; got != want {
				t.Fatalf("events:\n got %s\nwant %s", got, want)
			}
			if d := rec.find("done"); d["provider"] != "openai" {
				t.Errorf("done = %v", d)
			}
			if b := oai.requests(); len(b) != 1 || !strings.Contains(b[0], "warnings in Lisbon?") {
				t.Errorf("openai requests = %v", b)
			}
		})
	}
}

// A request a provider rejects as malformed is our bug: it ends the turn
// rather than spending the next provider on the same request.
func TestBadRequestDoesNotFailOver(t *testing.T) {
	_, oaiURL := newScripted(t, jsonError(http.StatusBadRequest, `{"error":{"message":"Invalid schema for function 'search_events'.","type":"invalid_request_error","param":"tools[0]","code":"invalid_function_parameters"}}`))
	gem, gemURL := newScripted(t)
	s := newService(t, newMemStore(), Config{Order: []string{"openai", "gemini"}}, openaiProvider(t, oaiURL), geminiProvider(t, gemURL))
	rec := turn(t, s, Request{Message: "q", Capabilities: allCaps})
	if e := rec.find("error"); e == nil || rec.find("notice") != nil {
		t.Errorf("events %s, error %v", rec.names(), e)
	}
	if n := len(gem.requests()); n != 0 {
		t.Errorf("gemini was called %d times", n)
	}
}
