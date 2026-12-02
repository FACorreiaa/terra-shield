// Package tools is the agent's one tool registry (ADR 39): data tools that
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
	Run         func(ctx context.Context, t *Turn, input json.RawMessage) (any, error)
}

// Action is a client action, sent to the app as a stream event.
type Action struct {
	Type   string         // dotted, as the clients name them: "map.fit"
	Fields map[string]any // the action's data
}

// Turn is what tools share within one turn: the client's capabilities, the
// actions sent, the event ids the data tools returned (the citable ones)
// and the ones the model pointed at.
type Turn struct {
	capabilities map[string]bool
	act          func(Action) error

	mu       sync.Mutex
	returned map[string]bool
	pointed  []string
	failed   error // the action that could not reach the client
}

// NewTurn starts a turn. act sends an action to the client.
func NewTurn(capabilities []string, act func(Action) error) *Turn {
	caps := make(map[string]bool, len(capabilities))
	for _, c := range capabilities {
		caps[strings.TrimSpace(c)] = true
	}
	return &Turn{capabilities: caps, act: act, returned: map[string]bool{}}
}

// Can reports whether the client applies an action ("map.fit", or
// "layer.set:flights" for one layer).
func (t *Turn) Can(capability string) bool { return t.capabilities[capability] }

// cite records event ids a data tool returned.
func (t *Turn) cite(ids ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range ids {
		if id != "" {
			t.returned[id] = true
		}
	}
}

// point records event ids the model pointed at: highlighted, opened or
// read in full.
func (t *Turn) point(ids ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range ids {
		if id != "" && !slices.Contains(t.pointed, id) {
			t.pointed = append(t.pointed, id)
		}
	}
}

// Citations are the events the model pointed at, in order, that a data
// tool returned this turn: an id the tools never returned is never a
// citation, however the model wrote it. Answers do not carry raw ids.
func (t *Turn) Citations() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []string{}
	for _, id := range t.pointed {
		if t.returned[id] {
			out = append(out, id)
		}
	}
	return out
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

// DataSpecs are the read-only tools, for the MCP server.
func (r *Registry) DataSpecs() []llm.ToolSpec {
	var out []llm.ToolSpec
	for i := range r.tools {
		if t := &r.tools[i]; t.Kind == KindData {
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
