// Package messages is the agent's adapter for Anthropic's Messages API
// (ADR 40), named for the wire format. It follows the house rules for
// Claude Haiku 5.5 (platform/infra/docs/llm-haiku-trial.md):
//   - no temperature, top_p or top_k, no assistant prefill, and no forced
//     tool_choice: Haiku 5.5 answers 400 to each;
//   - adaptive thinking, off when max_tokens is under 1024;
//   - tools are not strict (see renderTools);
//   - refusal, an empty max_tokens reply and any non-2xx fail over, except
//     a 400 or 422 about the request itself; a 400 about a usage limit or
//     credit balance is out of credits.
//
// The transcript is append-only and replayed byte for byte, as it was
// first added (without blank text, which the API refuses): thinking blocks
// are only valid unchanged, in the conversation that made them.
package messages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"shield/internal/agent/llm"
)

// ID is the provider id clients send.
const ID = "anthropic"

const (
	// minThinkingTokens: below it, thinking would leave no room to answer.
	minThinkingTokens = 1024
	defaultMaxTokens  = 4096
	defaultMaxRetries = 1
	// defaultStepTimeout leaves room in the 90 s turn for another provider
	// when one model call hangs.
	defaultStepTimeout = 45 * time.Second
	// maxRetryWait is the longest Retry-After worth waiting out: the SDK
	// follows any, and the user is watching.
	maxRetryWait = 3 * time.Second
)

// Options configure the provider. APIKey is required; the rest default.
type Options struct {
	APIKey     string
	BaseURL    string // tests only: a stub server
	Model      string
	Effort     string // output_config.effort; "" sends none
	Thinking   string // "adaptive" (default) or "disabled"
	MaxTokens  int64  // per step
	MaxRetries int    // the SDK's own, on 408, 409, 429 and 5xx; negative for none
	// StepTimeout bounds one model call with its retries.
	StepTimeout time.Duration
	HTTPClient  *http.Client
}

// Provider is Anthropic's Messages API.
type Provider struct {
	client anthropic.Client
	opts   Options
}

// New builds the provider.
func New(o Options) (*Provider, error) {
	if o.APIKey == "" {
		return nil, errors.New("messages: no API key")
	}
	if o.Model == "" {
		return nil, errors.New("messages: no model")
	}
	switch o.Thinking {
	case "":
		o.Thinking = "adaptive"
	case "adaptive", "disabled":
	default:
		return nil, fmt.Errorf("messages: thinking %q: adaptive or disabled", o.Thinking)
	}
	switch anthropic.OutputConfigEffort(o.Effort) {
	case "", anthropic.OutputConfigEffortLow, anthropic.OutputConfigEffortMedium, anthropic.OutputConfigEffortHigh,
		anthropic.OutputConfigEffortXhigh, anthropic.OutputConfigEffortMax:
	default:
		return nil, fmt.Errorf("messages: effort %q", o.Effort)
	}
	if o.MaxTokens <= 0 {
		o.MaxTokens = defaultMaxTokens
	}
	if o.MaxRetries < 0 {
		o.MaxRetries = 0
	} else if o.MaxRetries == 0 {
		o.MaxRetries = defaultMaxRetries
	}
	if o.StepTimeout <= 0 {
		o.StepTimeout = defaultStepTimeout
	}
	opts := []option.RequestOption{option.WithAPIKey(o.APIKey), option.WithMaxRetries(o.MaxRetries), option.WithMiddleware(noLongWaits)}
	if o.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(o.BaseURL))
	}
	if o.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(o.HTTPClient))
	}
	o.APIKey = "" // the client has it
	return &Provider{client: anthropic.NewClient(opts...), opts: o}, nil
}

// noLongWaits turns off the SDK's retry when the API asks for a longer wait
// than maxRetryWait, or one that is not in seconds: failing over is faster.
func noLongWaits(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	res, err := next(req)
	if res == nil {
		return nil, err
	}
	for header, unit := range map[string]time.Duration{"Retry-After": time.Second, "Retry-After-Ms": time.Millisecond} {
		v := res.Header.Get(header)
		if v == "" {
			continue
		}
		if n, perr := strconv.ParseFloat(v, 64); perr != nil || n*float64(unit) > float64(maxRetryWait) {
			res.Header.Set("X-Should-Retry", "false")
		}
	}
	return res, err
}

func (p *Provider) ID() string    { return ID }
func (p *Provider) Model() string { return p.opts.Model }
func (p *Provider) Label() string { return "Claude" }

// NewSession resumes from a transcript this provider saved: a JSON array
// of messages exactly as they were sent.
func (p *Provider) NewSession(system string, native json.RawMessage) (llm.Session, error) {
	s := &session{p: p, system: system}
	if len(native) > 0 {
		var raws []json.RawMessage
		if err := json.Unmarshal(native, &raws); err != nil {
			return nil, fmt.Errorf("messages: transcript: %w", err)
		}
		for _, r := range raws {
			s.msgs = append(s.msgs, param.Override[anthropic.MessageParam](r))
		}
	}
	return s, nil
}

type session struct {
	p      *Provider
	system string
	msgs   []anthropic.MessageParam
}

func (s *session) AddUser(text string) {
	s.msgs = append(s.msgs, anthropic.NewUserMessage(anthropic.NewTextBlock(text)))
}

// AddToolResults answers every call in one user message; the note, a text
// block after the results, is how a turn-scoped instruction stays in the
// transcript without editing it later.
func (s *session) AddToolResults(results []llm.ToolResult, note string) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(results)+1)
	for _, r := range results {
		blocks = append(blocks, anthropic.NewToolResultBlock(r.CallID, r.Content, r.IsError))
	}
	if note != "" {
		blocks = append(blocks, anthropic.NewTextBlock(note))
	}
	s.msgs = append(s.msgs, anthropic.NewUserMessage(blocks...))
}

func (s *session) Native() (json.RawMessage, error) {
	raws := make([]json.RawMessage, 0, len(s.msgs))
	for i := range s.msgs {
		b, err := json.Marshal(s.msgs[i])
		if err != nil {
			return nil, err
		}
		raws = append(raws, b)
	}
	return json.Marshal(raws)
}

func (s *session) params(tools []llm.ToolSpec) anthropic.MessageNewParams {
	o := &s.p.opts
	p := anthropic.MessageNewParams{
		Model:     o.Model,
		MaxTokens: o.MaxTokens,
		// The breakpoint on the system prompt caches tools and system
		// together; the top-level one moves with the growing history.
		System:       []anthropic.TextBlockParam{{Text: s.system, CacheControl: anthropic.NewCacheControlEphemeralParam()}},
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
		Messages:     s.msgs,
		Tools:        renderTools(tools),
	}
	if o.Thinking == "disabled" || o.MaxTokens < minThinkingTokens {
		p.Thinking = anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}}
	} else {
		p.Thinking = anthropic.ThinkingConfigParamUnion{OfAdaptive: &anthropic.ThinkingConfigAdaptiveParam{}}
	}
	if o.Effort != "" {
		p.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(o.Effort)}
	}
	return p
}

// renderTools offers the registry's tools. They are not strict: strict
// tools allow at most 24 optional and 16 union-typed parameters across a
// request (the API's 400s, seen on the first live check), and Ask's tools
// have more. Every tool validates its own input and answers a bad one
// with an error result the model can correct.
//
// The neutral schema's nullable optionals are rendered as a plain type
// left out of "required"; the tools decode a missing field and a null the
// same way.
func renderTools(specs []llm.ToolSpec) []anthropic.ToolUnionParam {
	if len(specs) == 0 {
		return nil // an empty list is still sent; none is omitted
	}
	out := make([]anthropic.ToolUnionParam, 0, len(specs))
	for i := range specs {
		spec := &specs[i]
		js := renderSchema(&spec.Input)
		schema := anthropic.ToolInputSchemaParam{
			Properties:  js["properties"],
			ExtraFields: map[string]any{"additionalProperties": false},
		}
		if req, _ := js["required"].([]string); len(req) > 0 {
			schema.Required = req
		}
		t := anthropic.ToolParam{
			Name:        spec.Name,
			Description: anthropic.String(spec.Description),
			InputSchema: schema,
		}
		out = append(out, anthropic.ToolUnionParam{OfTool: &t})
	}
	return out
}

// renderSchema is JSON Schema without unions: Nullable marks a property
// optional, and is otherwise ignored.
func renderSchema(s *llm.Schema) map[string]any {
	m := map[string]any{"type": s.Type}
	if s.Description != "" {
		m["description"] = s.Description
	}
	if len(s.Enum) > 0 {
		m["enum"] = s.Enum
	}
	if s.Items != nil {
		m["items"] = renderSchema(s.Items)
	}
	if s.Type == "object" {
		props := make(map[string]any, len(s.Properties))
		var required []string
		for i := range s.Properties {
			p := &s.Properties[i]
			props[p.Name] = renderSchema(&p.Schema)
			if !p.Schema.Nullable {
				required = append(required, p.Name)
			}
		}
		m["properties"] = props
		if len(required) > 0 {
			m["required"] = required
		}
		m["additionalProperties"] = false
	}
	return m
}

// Step streams one model call. On any error the transcript is left as it
// was, so a failed step can be retried elsewhere.
func (s *session) Step(turn context.Context, tools []llm.ToolSpec, onText func(string)) (llm.StepResult, error) {
	ctx, cancel := context.WithTimeout(turn, s.p.opts.StepTimeout)
	defer cancel()
	stream := s.p.client.Messages.NewStreaming(ctx, s.params(tools))
	defer func() { _ = stream.Close() }()

	var msg anthropic.Message
	for stream.Next() {
		event := stream.Current()
		if err := msg.Accumulate(event); err != nil {
			return llm.StepResult{Usage: usage(&msg.Usage)}, fmt.Errorf("%w: anthropic stream: %w", llm.ErrUnavailable, err)
		}
		if delta, ok := event.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
			if text, ok := delta.Delta.AsAny().(anthropic.TextDelta); ok && text.Text != "" && onText != nil {
				onText(text.Text)
			}
		}
	}
	res := llm.StepResult{Usage: usage(&msg.Usage)}
	if err := stream.Err(); err != nil {
		return res, classify(turn, err)
	}
	// The API refuses a transcript with a blank text block, though it can
	// send one.
	msg.Content = slices.DeleteFunc(msg.Content, func(b anthropic.ContentBlockUnion) bool {
		return b.Type == "text" && strings.TrimSpace(b.Text) == ""
	})

	var text strings.Builder
	for i := range msg.Content {
		switch b := msg.Content[i].AsAny().(type) {
		case anthropic.TextBlock:
			text.WriteString(b.Text)
		case anthropic.ToolUseBlock:
			res.Calls = append(res.Calls, llm.ToolCall{ID: b.ID, Name: b.Name, Input: json.RawMessage(b.JSON.Input.Raw())})
		}
	}
	res.Text = text.String()

	switch msg.StopReason {
	case anthropic.StopReasonToolUse:
		if len(res.Calls) == 0 {
			return res, fmt.Errorf("%w: anthropic: tool_use with no call", llm.ErrUnavailable)
		}
		res.Stop = llm.StopToolUse
	case anthropic.StopReasonEndTurn, anthropic.StopReasonStopSequence:
		// A call needs its result whatever the stop reason says, or the API
		// refuses the transcript from then on.
		res.Stop = llm.StopDone
		if len(res.Calls) > 0 {
			res.Stop = llm.StopToolUse
		}
	case anthropic.StopReasonMaxTokens:
		// A cut answer with text is kept; a cut tool call or an answer
		// thinking spent entirely is another provider's to try.
		if res.Text == "" || len(res.Calls) > 0 {
			return res, fmt.Errorf("%w: anthropic: max_tokens", llm.ErrTruncated)
		}
		res.Stop = llm.StopDone
	case anthropic.StopReasonRefusal:
		return res, fmt.Errorf("%w: anthropic: %s", llm.ErrRefused, msg.StopDetails.Category)
	case anthropic.StopReasonModelContextWindowExceeded:
		return res, fmt.Errorf("%w: anthropic: context window", llm.ErrTruncated)
	default:
		return res, fmt.Errorf("%w: anthropic: stop reason %q", llm.ErrUnavailable, msg.StopReason)
	}
	if res.Text != "" || len(res.Calls) > 0 {
		s.msgs = append(s.msgs, msg.ToParam())
	} // else it said nothing, and a message without content is refused, too
	return res, nil
}

func usage(u *anthropic.Usage) llm.Usage {
	return llm.Usage{
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheReadTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens,
	}
}

// classify maps an API error to a failover class. Every non-2xx fails over
// except a 400 or 422 that is not about money: that is a bad request, and
// another provider would not fix the code that sent it. Only the turn's own
// end is not the provider's failure: a dial or step timeout is, and those
// look like context errors, too.
func classify(turn context.Context, err error) error {
	if turn.Err() != nil {
		return turn.Err()
	}
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return fmt.Errorf("%w: anthropic: %w", llm.ErrUnavailable, err)
	}
	status := apiErr.StatusCode
	detail := apiMessage(apiErr)
	lower := strings.ToLower(detail)
	switch {
	case status == http.StatusPaymentRequired, strings.Contains(lower, "credit balance"), strings.Contains(lower, "usage limit"):
		return fmt.Errorf("%w: anthropic %d: %s", llm.ErrOutOfCredits, status, detail)
	case status == http.StatusBadRequest, status == http.StatusUnprocessableEntity:
		return fmt.Errorf("anthropic %d: %s", status, detail)
	default: // 401, 403, 404 (a retired model), 408, 409, 413, 429, 5xx, 529
		return fmt.Errorf("%w: anthropic %d: %s", llm.ErrUnavailable, status, detail)
	}
}

// apiMessage is the API's own error message, without the request line the
// SDK's Error() adds.
func apiMessage(e *anthropic.Error) string {
	var body struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if raw := e.RawJSON(); raw != "" && json.Unmarshal([]byte(raw), &body) == nil && body.Error.Message != "" {
		return body.Error.Type + ": " + body.Error.Message
	}
	return http.StatusText(e.StatusCode)
}
