// Package llmtest is a scripted llm.Provider for tests and local
// development: no network, no key. Each step pops the next scripted reply.
package llmtest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"shield/internal/agent/llm"
)

// Reply is one scripted step: a result, or an error.
type Reply struct {
	Text  string
	Calls []llm.ToolCall
	Usage llm.Usage
	Err   error
	// Wait blocks the step until the context ends (a slow provider).
	Wait bool
}

// Message is one entry of the fake's transcript.
type Message struct {
	Role    string           `json:"role"` // user | assistant | tool | note
	Text    string           `json:"text,omitempty"`
	Calls   []llm.ToolCall   `json:"calls,omitempty"`
	Results []llm.ToolResult `json:"results,omitempty"`
}

// Provider replays its script, shared by every session it makes.
type Provider struct {
	IDValue, ModelValue string

	mu      sync.Mutex
	script  []Reply
	Systems []string         // the system prompt of each session made
	Offered [][]llm.ToolSpec // the tools offered at each step
}

// New makes a provider with a script.
func New(id string, script ...Reply) *Provider {
	return &Provider{IDValue: id, ModelValue: id + "-model", script: script}
}

// Push appends replies to the script.
func (p *Provider) Push(r ...Reply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.script = append(p.script, r...)
}

// Left is how many replies are unused.
func (p *Provider) Left() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.script)
}

func (p *Provider) ID() string    { return p.IDValue }
func (p *Provider) Model() string { return p.ModelValue }
func (p *Provider) Label() string { return "Fake " + p.IDValue }

// NewSession resumes from a transcript the fake saved.
func (p *Provider) NewSession(system string, native json.RawMessage) (llm.Session, error) {
	p.mu.Lock()
	p.Systems = append(p.Systems, system)
	p.mu.Unlock()
	s := &Session{p: p}
	if len(native) > 0 {
		if err := json.Unmarshal(native, &s.Messages); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Session is the fake's conversation.
type Session struct {
	p        *Provider
	Messages []Message
}

func (s *Session) AddUser(text string) {
	s.Messages = append(s.Messages, Message{Role: "user", Text: text})
}

func (s *Session) Step(ctx context.Context, tools []llm.ToolSpec, onText func(string)) (llm.StepResult, error) {
	s.p.mu.Lock()
	s.p.Offered = append(s.p.Offered, tools)
	if len(s.p.script) == 0 {
		s.p.mu.Unlock()
		return llm.StepResult{}, errors.New("llmtest: script exhausted")
	}
	r := s.p.script[0]
	s.p.script = s.p.script[1:]
	s.p.mu.Unlock()

	if r.Wait {
		<-ctx.Done()
		return llm.StepResult{}, ctx.Err()
	}
	if r.Text != "" && onText != nil {
		// Two deltas, as a stream would send them.
		half := len(r.Text) / 2
		onText(r.Text[:half])
		onText(r.Text[half:])
	}
	if r.Err != nil {
		return llm.StepResult{Text: r.Text, Usage: r.Usage}, r.Err
	}
	stop := llm.StopDone
	if len(r.Calls) > 0 {
		stop = llm.StopToolUse
	}
	if r.Text != "" || len(r.Calls) > 0 { // as the adapters: nothing said, nothing kept
		s.Messages = append(s.Messages, Message{Role: "assistant", Text: r.Text, Calls: r.Calls})
	}
	return llm.StepResult{Text: r.Text, Calls: r.Calls, Stop: stop, Usage: r.Usage}, nil
}

func (s *Session) AddToolResults(results []llm.ToolResult, note string) {
	s.Messages = append(s.Messages, Message{Role: "tool", Results: results})
	if note != "" {
		s.Messages = append(s.Messages, Message{Role: "note", Text: note})
	}
}

func (s *Session) Native() (json.RawMessage, error) { return json.Marshal(s.Messages) }
