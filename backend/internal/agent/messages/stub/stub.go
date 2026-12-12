// Package stub is a scripted stand-in for Anthropic's Messages API, so the
// web and Apple Ask panels can be built against a real Shield server with
// no key and no cost (ADR 40). It runs the real adapter, loop and tools:
// only the model is scripted. Development only; see cmd/ask-stub.
//
// The script, by the words in the user's message:
//   - "zoom", "fly" or "show": map_fit on Lisbon, then an answer with no text;
//   - "error": the API is overloaded, so the turn ends "unavailable";
//   - "slow": the default script, ten times slower;
//   - anything else: search_events (by the hazard the message names), then
//     events_highlight on what it found, then a short answer streamed in
//     words. Every answer says it came from the stub.
//
// Like Claude Haiku 5.5, it answers 400 to temperature, top_p, top_k and an
// assistant prefill (platform/infra/docs/llm-haiku-trial.md).
package stub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Model is the model id the stub reports.
const Model = "ask-stub"

// lisbon is where "zoom" goes: [west, south, east, north].
var lisbon = []float64{-9.6, 38.6, -9.0, 39.0}

// hazards maps words in the question to a search_events type.
var hazards = []struct{ word, typ string }{
	{"quake", "earthquake"},
	{"sismo", "earthquake"},
	{"terramoto", "earthquake"},
	{"seism", "earthquake"},
	{"flood", "flood"},
	{"cheia", "flood"},
	{"inunda", "flood"},
	{"hurricane", "tropical_cyclone"},
	{"typhoon", "tropical_cyclone"},
	{"cyclone", "tropical_cyclone"},
	{"furac", "tropical_cyclone"},
	{"storm", "storm"},
	{"tempest", "storm"},
	{"volcan", "volcano"},
	{"vulc", "volcano"},
	{"wildfire", "wildfire"},
	{"incênd", "wildfire"},
}

// Handler serves POST /v1/messages. delay is the pause between streamed
// words; "slow" multiplies it by ten.
func Handler(delay time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		var req request
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
			apiError(w, http.StatusBadRequest, "invalid_request_error", "body: "+err.Error())
			return
		}
		if msg := req.refused(); msg != "" {
			apiError(w, http.StatusBadRequest, "invalid_request_error", msg)
			return
		}
		question, last, results := req.turn()
		q := strings.ToLower(question)
		if strings.Contains(q, "error") {
			w.Header().Set("X-Should-Retry", "false")
			apiError(w, 529, "overloaded_error", "Overloaded (ask-stub: the message asked for an error)")
			return
		}
		// Per request: the handler's delay is shared by every request, and
		// multiplying it in place made each "slow" message slow every later
		// one ten times more, until every turn timed out.
		s := &stream{w: w, ctx: r.Context(), delay: delay}
		if strings.Contains(q, "slow") {
			s.delay *= 10
		}
		s.start()
		switch {
		case last == "" && containsAny(q, "zoom", "fly", "show"):
			s.toolUse("toolu_fit", "map_fit", map[string]any{"bbox": lisbon})
		case last == "":
			s.text("Let me check.\n\n")
			in := map[string]any{"limit": 5}
			for _, h := range hazards {
				if strings.Contains(q, h.word) {
					in["types"] = []string{h.typ}
					break
				}
			}
			s.toolUse("toolu_search", "search_events", in)
		case last == "search_events":
			found := events(results)
			if len(found) == 0 {
				s.text("(Ask stub, no model.) Shield's sources list no matching active events right now. Local authorities have the final word.")
				break
			}
			ids := make([]string, 0, 3)
			for _, e := range found[:min(3, len(found))] {
				ids = append(ids, e.ID)
			}
			s.toolUse("toolu_highlight", "events_highlight", map[string]any{"ids": ids})
		case last == "events_highlight":
			found := events(req.resultsOf("search_events"))
			var b strings.Builder
			b.WriteString("(Ask stub, no model.) The sources show:\n")
			for _, e := range found[:min(3, len(found))] {
				fmt.Fprintf(&b, "- %s: %s, Shield severity %s.\n", sourceName(e.Source), e.Title, e.Severity)
			}
			s.text(strings.TrimSpace(b.String()))
		case last == "map_fit":
			// An answer that ends on its action, with no words (docs/agent.md).
		default:
			s.text("(Ask stub, no model.) Done.")
		}
		s.end()
	})
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func sourceName(id string) string {
	if id == "" {
		return "A source"
	}
	return strings.ToUpper(id)
}

// --- the request ---

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

type message struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

func (m *message) blocks() []block {
	var bs []block
	if json.Unmarshal(m.Content, &bs) == nil {
		return bs
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return []block{{Type: "text", Text: s}}
	}
	return nil
}

type request struct {
	Messages    []message `json:"messages"`
	Temperature *float64  `json:"temperature"`
	TopP        *float64  `json:"top_p"`
	TopK        *int      `json:"top_k"`
}

func (r *request) refused() string {
	switch {
	case r.Temperature != nil, r.TopP != nil, r.TopK != nil:
		return "temperature, top_p and top_k are not supported on this model"
	case len(r.Messages) == 0:
		return "messages: at least one message is required"
	case r.Messages[len(r.Messages)-1].Role != "user":
		return "This model does not support assistant message prefill. The conversation must end with a user message."
	}
	return ""
}

// turn finds the user's question for this turn, the last tool the model
// called in it ("" on the turn's first step) and that call's results.
func (r *request) turn() (question, last string, results []string) {
	start := 0
	for i := len(r.Messages) - 1; i >= 0; i-- {
		if r.Messages[i].Role != "user" {
			continue
		}
		for _, b := range r.Messages[i].blocks() {
			if b.Type == "text" && strings.HasPrefix(b.Text, "<context>") {
				question, start = afterContext(b.Text), i
			}
		}
		if question != "" {
			break
		}
	}
	for i := start + 1; i < len(r.Messages); i++ {
		if r.Messages[i].Role == "assistant" {
			for _, b := range r.Messages[i].blocks() {
				if b.Type == "tool_use" {
					last = b.Name
				}
			}
		}
	}
	if last != "" {
		results = r.resultsOf(last)
	}
	return question, last, results
}

// resultsOf are the results of the last call to tool in this request.
func (r *request) resultsOf(tool string) []string {
	ids := map[string]bool{}
	var out []string
	for i := range r.Messages {
		for _, b := range r.Messages[i].blocks() {
			switch {
			case b.Type == "tool_use" && b.Name == tool:
				clear(ids)
				out = nil
				ids[b.ID] = true
			case b.Type == "tool_result" && ids[b.ToolUseID]:
				out = append(out, resultText(b.Content))
			}
		}
	}
	return out
}

func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var bs []block
	_ = json.Unmarshal(raw, &bs)
	var b strings.Builder
	for _, x := range bs {
		b.WriteString(x.Text)
	}
	return b.String()
}

func afterContext(text string) string {
	for _, end := range []string{"</earlier_conversation>", "</context>"} {
		if i := strings.LastIndex(text, end); i >= 0 {
			return strings.TrimSpace(text[i+len(end):])
		}
	}
	return text
}

type found struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Source   string `json:"source"`
	Severity string `json:"severity"`
}

func events(results []string) []found {
	var out []found
	for _, r := range results {
		var res struct {
			Events []found `json:"events"`
		}
		if json.Unmarshal([]byte(r), &res) == nil {
			out = append(out, res.Events...)
		}
	}
	return out
}

// --- the stream ---

type stream struct {
	w     http.ResponseWriter
	ctx   context.Context // the request's: done when the client leaves (Stop)
	delay time.Duration
	index int
	stop  string
}

func (s *stream) event(name string, data any) {
	if s.ctx.Err() != nil {
		return // the client left; nothing more to send
	}
	b, _ := json.Marshal(data)
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, b)
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *stream) start() {
	s.w.Header().Set("Content-Type", "text/event-stream")
	s.stop = "end_turn"
	s.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_stub", "type": "message", "role": "assistant", "model": Model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 0, "output_tokens": 0},
	}})
}

func (s *stream) text(t string) {
	s.event("content_block_start", map[string]any{"type": "content_block_start", "index": s.index, "content_block": map[string]any{"type": "text", "text": ""}})
	for i, word := range strings.SplitAfter(t, " ") {
		if i > 0 && !s.pause() {
			return
		}
		s.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": s.index, "delta": map[string]any{"type": "text_delta", "text": word}})
	}
	s.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": s.index})
	s.index++
}

// pause waits between words, or until the client leaves; false then.
func (s *stream) pause() bool {
	t := time.NewTimer(s.delay)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-s.ctx.Done():
		return false
	}
}

func (s *stream) toolUse(id, name string, input any) {
	b, _ := json.Marshal(input)
	s.event("content_block_start", map[string]any{"type": "content_block_start", "index": s.index, "content_block": map[string]any{"type": "tool_use", "id": id, "name": name, "input": map[string]any{}}})
	s.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": s.index, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(b)}})
	s.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": s.index})
	s.index++
	s.stop = "tool_use"
}

func (s *stream) end() {
	s.event("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": s.stop, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 0}})
	s.event("message_stop", map[string]any{"type": "message_stop"})
}

func apiError(w http.ResponseWriter, status int, typ, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	b, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": typ, "message": msg}})
	_, _ = w.Write(b)
}
