// Package tools is the agent's one tool registry (ADR 40): data tools that
// read Shield's own repositories in-process, and client-action tools that
// the stream carries to the app. Every provider sees the same list, and the
// MCP server (phase 2) serves its data tools.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"shield/internal/agent/llm"
	"shield/internal/domain"
	"shield/internal/httpx"
)

// MaxResultBytes caps one tool result. List tools cut their items to fit
// and say so; anything else that is still too large is an error.
const MaxResultBytes = 12 * 1024

// Kind separates tools that read data from tools that act on the client.
type Kind int

const (
	// KindData tools read Shield's data.
	KindData Kind = iota
	// KindAction tools drive the client's map and filters.
	KindAction
)

// Tool is one tool.
type Tool struct {
	Name        string
	Description string
	Input       llm.Schema
	Kind        Kind
	// External: each call reaches a third-party service, whose quota the
	// map shares. Ask may use it; the MCP server does not serve it.
	External bool
	Run      func(ctx context.Context, t *Turn, input json.RawMessage) (any, error)
}

// Action is a client action, sent to the app as a stream event.
type Action struct {
	Type   string         // dotted, as the clients name them: "map.fit"
	Fields map[string]any // the action's data
}

// Turn is what tools share within one turn: the client's capabilities, the
// actions sent, the events the data tools returned (the citable ones, with
// those of the conversation's earlier turns) and the ids the model pointed
// at.
type Turn struct {
	capabilities map[string]bool
	act          func(Action) error
	earlier      []domain.AgentEvent

	mu       sync.Mutex
	returned []domain.AgentEvent
	pointed  []string
	acted    bool  // an action reached the client
	failed   error // the action that could not reach the client
}

// NewTurn starts a turn. act sends an action to the client; earlier are the
// events returned earlier in the conversation.
func NewTurn(capabilities []string, act func(Action) error, earlier ...domain.AgentEvent) *Turn {
	caps := make(map[string]bool, len(capabilities))
	for _, c := range capabilities {
		caps[strings.TrimSpace(c)] = true
	}
	return &Turn{capabilities: caps, act: act, earlier: earlier}
}

// Can reports whether the client applies an action ("map.fit", or
// "layer.set:flights" for one layer).
func (t *Turn) Can(capability string) bool { return t.capabilities[capability] }

// cite records events a data tool returned.
func (t *Turn) cite(events ...domain.AgentEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range events {
		t.returned = remember(t.returned, events[i])
	}
}

// remember adds e as the newest of events, once. A related event comes
// without its times: it does not replace a fuller record.
func remember(events []domain.AgentEvent, e domain.AgentEvent) []domain.AgentEvent {
	if e.ID == "" {
		return events
	}
	if i := slices.IndexFunc(events, func(x domain.AgentEvent) bool { return x.ID == e.ID }); i >= 0 {
		if e.UpdatedAt.IsZero() {
			e = events[i]
		}
		events = slices.Delete(events, i, i+1)
	}
	return append(events, e)
}

// point records event ids the model pointed at: highlighted, opened or
// read in full. The caller has checked that a tool returned them.
func (t *Turn) point(ids ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range ids {
		if id != "" && !slices.Contains(t.pointed, id) {
			t.pointed = append(t.pointed, id)
		}
	}
}

// Citations are the events the answer is about: those the model pointed
// at, in order, or, when it pointed at none, those the answer names. Either
// way only events a data tool returned in this conversation: an id the
// tools never returned is never a citation, however the model wrote it.
func (t *Turn) Citations(answer string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := append([]string{}, t.pointed...)
	if len(out) == 0 {
		out = append(out, mentions(answer, t.returned)...)
	}
	if len(out) == 0 {
		out = append(out, mentions(answer, t.earlier)...)
	}
	return out
}

// maxRemembered bounds the events a conversation keeps as citable.
const maxRemembered = 200

// Events are the conversation's citable events after this turn, the newest
// last.
func (t *Turn) Events() []domain.AgentEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := slices.Clone(t.earlier)
	for i := range t.returned {
		out = remember(out, t.returned[i])
	}
	return out[max(0, len(out)-maxRemembered):]
}

// known are the ids of ids that a data tool returned in this conversation.
func (t *Turn) known(ids ...string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, id := range ids {
		is := func(e domain.AgentEvent) bool { return e.ID == id }
		if slices.ContainsFunc(t.returned, is) || slices.ContainsFunc(t.earlier, is) {
			out = append(out, id)
		}
	}
	return out
}

// Acted reports whether an action reached the client this turn.
func (t *Turn) Acted() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.acted
}

// Err is the error that stopped an action reaching the client: the turn
// must end, since the client is gone.
func (t *Turn) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.failed
}

func (t *Turn) fail(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.failed == nil {
		t.failed = err
	}
}

// Registry holds the tools, in a fixed order (it is part of the cached
// prompt prefix).
type Registry struct {
	tools  []Tool
	byName map[string]*Tool
}

// NewRegistry checks and indexes tools.
func NewRegistry(tools ...Tool) (*Registry, error) {
	r := &Registry{tools: tools, byName: make(map[string]*Tool, len(tools))}
	for i := range r.tools {
		t := &r.tools[i]
		if err := checkName(t.Name); err != nil {
			return nil, err
		}
		if _, dup := r.byName[t.Name]; dup {
			return nil, fmt.Errorf("tools: duplicate %q", t.Name)
		}
		if t.Input.Type != "object" {
			return nil, fmt.Errorf("tools: %s: input must be an object", t.Name)
		}
		r.byName[t.Name] = t
	}
	return r, nil
}

// checkName holds every provider's rule: 1–64 of letters, digits, _ and -.
func checkName(name string) error {
	if name == "" || len(name) > 64 {
		return fmt.Errorf("tools: name %q: 1 to 64 characters", name)
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return fmt.Errorf("tools: name %q: only letters, digits, _ and -", name)
		}
	}
	return nil
}

// Specs are the tools as offered to the model.
func (r *Registry) Specs() []llm.ToolSpec {
	out := make([]llm.ToolSpec, 0, len(r.tools))
	for i := range r.tools {
		t := &r.tools[i]
		out = append(out, llm.ToolSpec{Name: t.Name, Description: t.Description, Input: t.Input})
	}
	return out
}

// DataSpecs are the read-only tools that read only Shield's own data, for
// the MCP server: no client actions, nothing External.
func (r *Registry) DataSpecs() []llm.ToolSpec {
	var out []llm.ToolSpec
	for i := range r.tools {
		if t := &r.tools[i]; t.Kind == KindData && !t.External {
			out = append(out, llm.ToolSpec{Name: t.Name, Description: t.Description, Input: t.Input})
		}
	}
	return out
}

// Names lists the tool names.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.tools))
	for i := range r.tools {
		out = append(out, r.tools[i].Name)
	}
	return out
}

// IsAction reports whether name is a tool that drives the client.
func (r *Registry) IsAction(name string) bool {
	t, ok := r.byName[name]
	return ok && t.Kind == KindAction
}

// Refuse answers a call without running it.
func Refuse(call llm.ToolCall, reason string) llm.ToolResult {
	return errorResult(llm.ToolResult{CallID: call.ID, Name: call.Name}, reason)
}

// Run runs one call. A tool error becomes an error result the model can
// read and correct (a bad parameter names itself, like the API's 400s); an
// internal failure is reported without its details.
func (r *Registry) Run(ctx context.Context, t *Turn, call llm.ToolCall) llm.ToolResult {
	res := llm.ToolResult{CallID: call.ID, Name: call.Name}
	tool, ok := r.byName[call.Name]
	if !ok {
		return errorResult(res, "unknown tool "+call.Name)
	}
	input := call.Input
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	out, err := tool.Run(ctx, t, input)
	if err != nil {
		var he *httpx.Error
		switch {
		case errors.As(err, &he) && he.Status < 500:
			return errorResult(res, he.Reason)
		case errors.Is(err, errInput):
			return errorResult(res, err.Error())
		case ctx.Err() != nil:
			return errorResult(res, "canceled")
		default:
			return errorResult(res, "the data could not be read right now")
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return errorResult(res, "the result could not be encoded")
	}
	if len(b) > MaxResultBytes {
		return errorResult(res, "the result is too large; narrow the query (a smaller area, fewer types, or a lower limit)")
	}
	res.Content = string(b)
	return res
}

func errorResult(res llm.ToolResult, msg string) llm.ToolResult {
	b, _ := json.Marshal(map[string]string{"error": msg})
	res.Content, res.IsError = string(b), true
	return res
}

// errInput marks a bad tool input.
var errInput = errors.New("invalid input")

func inputErr(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{errInput}, args...)...)
}

// decode reads a tool input strictly: unknown fields are a mistake.
func decode(input json.RawMessage, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(input)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return inputErr("%v", err)
	}
	return nil
}

// fit cuts items until build(items) encodes within MaxResultBytes, halving
// each time; truncated reports whether anything was cut.
func fit[T any](items []T, build func(items []T, truncated bool) any) any {
	truncated := false
	for {
		out := build(items, truncated)
		b, err := json.Marshal(out)
		if err != nil || len(b) <= MaxResultBytes || len(items) <= 1 {
			return out
		}
		items, truncated = items[:len(items)/2], true
	}
}
