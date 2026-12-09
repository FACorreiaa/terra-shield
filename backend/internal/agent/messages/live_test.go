package messages

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"shield/internal/agent/llm"
)

// testdata/live holds streams Claude Haiku 5.5 sent in the live eval of
// 2026-12-09 (ADR 40's gate), response bodies only. The hand-built streams
// in messages_test.go follow the docs; these show what the API really sends.

func live(t *testing.T, name string) reply {
	t.Helper()
	b, err := os.ReadFile("testdata/live/" + name + ".sse")
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: http.StatusOK, body: string(b)}
}

func liveTools(names ...string) []llm.ToolSpec {
	out := make([]llm.ToolSpec, 0, len(names))
	for _, n := range names {
		spec := searchTool
		spec.Name = n
		out = append(out, spec)
	}
	return out
}

// The real API ended a reply with no content at all after an answer that
// came with its highlight, four times in 20 questions. The next turn must
// still be accepted.
func TestLiveAnswerThenEmptyReply(t *testing.T) {
	stub, srv := newStub(t, live(t, "answer_with_highlight"), live(t, "empty_after_highlight"), sse(textBlock(0, "Hi."), msgEnd("end_turn", 1)))
	p := provider(t, srv.URL, nil)
	sess, _ := p.NewSession("s", nil)
	sess.AddUser("Há avisos de mau tempo na Grécia?")
	tools := liveTools("events_highlight")
	res, err := sess.Step(context.Background(), tools, nil)
	if err != nil || res.Stop != llm.StopToolUse || len(res.Calls) != 1 || res.Calls[0].Name != "events_highlight" || !strings.Contains(res.Text, "Grécia") {
		t.Fatalf("%+v, %v", res, err)
	}
	if !json.Valid(res.Calls[0].Input) || res.Usage.CacheReadTokens == 0 {
		t.Errorf("input %s, usage %+v", res.Calls[0].Input, res.Usage)
	}
	sess.AddToolResults([]llm.ToolResult{{CallID: res.Calls[0].ID, Content: `{"highlighted":true}`}}, "")
	res, err = sess.Step(context.Background(), tools, nil)
	if err != nil || res.Stop != llm.StopDone || res.Text != "" || len(res.Calls) != 0 {
		t.Fatalf("empty reply: %+v, %v", res, err)
	}
	native, _ := sess.Native()
	next, err := p.NewSession("s", native)
	if err != nil {
		t.Fatal(err)
	}
	next.AddUser("obrigado")
	if _, err := next.Step(context.Background(), tools, nil); err != nil {
		t.Fatal(err)
	}
	if got := stub.body(2)["messages"].([]any); len(got) != 4 {
		t.Errorf("%d messages replayed, want the question, the answer, the result and the new one", len(got))
	}
}

// Thinking with three calls in one reply; the thinking block, signature
// included, is sent back unchanged.
func TestLiveThinkingAndThreeCalls(t *testing.T) {
	stub, srv := newStub(t, live(t, "thinking_three_calls"), live(t, "answer"))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("Show me the biggest one on the map.")
	tools := liveTools("events_highlight", "map_fly_to", "event_open")
	res, err := sess.Step(context.Background(), tools, nil)
	if err != nil || res.Stop != llm.StopToolUse || len(res.Calls) != 3 {
		t.Fatalf("%+v, %v", res, err)
	}
	results := make([]llm.ToolResult, 0, 3)
	for _, c := range res.Calls {
		if !json.Valid(c.Input) {
			t.Errorf("%s input %s", c.Name, c.Input)
		}
		results = append(results, llm.ToolResult{CallID: c.ID, Content: `{"done":true}`})
	}
	sess.AddToolResults(results, "")
	if res, err = sess.Step(context.Background(), tools, nil); err != nil || res.Stop != llm.StopDone || !strings.Contains(res.Text, "M 5.9") {
		t.Fatalf("%+v, %v", res, err)
	}
	sent, _ := json.Marshal(stub.body(1)["messages"])
	recorded, _ := os.ReadFile("testdata/live/thinking_three_calls.sse")
	var sig string
	for _, line := range strings.Split(string(recorded), "\n") {
		var e struct {
			Delta struct {
				Type      string `json:"type"`
				Signature string `json:"signature"`
			} `json:"delta"`
		}
		if strings.HasPrefix(line, "data: ") && json.Unmarshal([]byte(line[6:]), &e) == nil && e.Delta.Type == "signature_delta" {
			sig = e.Delta.Signature
		}
	}
	if sig == "" || !strings.Contains(string(sent), sig) {
		t.Error("the thinking signature was not sent back")
	}
}

func TestLiveSearchCall(t *testing.T) {
	_, srv := newStub(t, live(t, "search_call"))
	sess, _ := provider(t, srv.URL, nil).NewSession("s", nil)
	sess.AddUser("What are the strongest earthquakes in the last 24 hours?")
	res, err := sess.Step(context.Background(), []llm.ToolSpec{searchTool}, nil)
	if err != nil || len(res.Calls) != 1 || res.Calls[0].Name != "search_events" || !strings.Contains(string(res.Calls[0].Input), "magnitude") {
		t.Fatalf("%+v, %v", res, err)
	}
}
