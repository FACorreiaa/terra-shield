// Package llm is the port between Shield's agent loop and a model
// provider (ADR 39). Each adapter speaks one wire format (Anthropic
// Messages, Gemini generateContent, OpenAI Chat Completions) and owns its
// native transcript, so tool calls and thinking blocks are replayed exactly
// as the provider produced them. Nothing here names a vendor.
package llm

import (
	"context"
	"encoding/json"
	"errors"
)

// Provider builds sessions for one configured model.
type Provider interface {
	// ID is the stable key clients send ("anthropic", "gemini", "openai").
	ID() string
	// Model is the model the provider calls.
	Model() string
	// Label is the human name shown in the provider picker.
	Label() string
	// NewSession starts a conversation, or resumes one from a native
	// transcript the same provider saved (nil starts empty).
	NewSession(system string, native json.RawMessage) (Session, error)
}

// Session is one conversation with one provider. It is not safe for
// concurrent use: the agent runs one turn per conversation at a time.
type Session interface {
	// AddUser appends a user message.
	AddUser(text string)
	// Step sends the conversation with the tools offered and returns the
	// model's reply. Text is streamed to onText as it arrives, on the
	// caller's goroutine, before Step returns. A failed step leaves the
	// transcript as it was before the step.
	Step(ctx context.Context, tools []ToolSpec, onText func(delta string)) (StepResult, error)
	// AddToolResults answers every call of the last step, in one message.
	// A non-empty note is added after the results as text from the user
	// (the agent's "last tool step, answer now").
	AddToolResults(results []ToolResult, note string)
	// Native is the transcript in the provider's own format, for saving.
	Native() (json.RawMessage, error)
}

// ToolSpec is a tool as offered to the model.
type ToolSpec struct {
	Name        string
	Description string
	Input       Schema
}

// ToolCall is one call the model made.
type ToolCall struct {
	ID    string // the provider's call id, echoed in the result
	Name  string
	Input json.RawMessage
}

// ToolResult answers one call.
type ToolResult struct {
	CallID  string
	Name    string // Gemini answers by name, not id
	Content string // JSON
	IsError bool
}

// Stop is why a step ended.
type Stop string

const (
	// StopDone is a final answer.
	StopDone Stop = "done"
	// StopToolUse means the model wants the calls run.
	StopToolUse Stop = "tool_use"
)

// Usage is what one step cost, as the provider reported it.
type Usage struct {
	InputTokens      int64 `json:"input"`
	OutputTokens     int64 `json:"output"`
	CacheReadTokens  int64 `json:"cacheRead"`
	CacheWriteTokens int64 `json:"cacheWrite"`
}

// Add sums usage.
func (u *Usage) Add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CacheReadTokens += o.CacheReadTokens
	u.CacheWriteTokens += o.CacheWriteTokens
}

// StepResult is the model's reply to one step.
type StepResult struct {
	Text  string
	Calls []ToolCall
	Stop  Stop
	Usage Usage
}

// Failover errors: the agent moves to the next provider on any of these
// (ADR 39). Adapters wrap them, so errors.Is works.
var (
	// ErrUnavailable is an outage, overload or rate limit that outlasted
	// the SDK's own retries.
	ErrUnavailable = errors.New("provider unavailable")
	// ErrOutOfCredits is a spend cap or empty balance.
	ErrOutOfCredits = errors.New("provider out of credits")
	// ErrRefused is a safety refusal.
	ErrRefused = errors.New("provider refused")
	// ErrTruncated is a reply cut off at the output limit with nothing
	// usable in it.
	ErrTruncated = errors.New("provider reply truncated")
)

// Failover reports whether err should move the turn to another provider.
func Failover(err error) bool {
	return errors.Is(err, ErrUnavailable) || errors.Is(err, ErrOutOfCredits) ||
		errors.Is(err, ErrRefused) || errors.Is(err, ErrTruncated)
}
