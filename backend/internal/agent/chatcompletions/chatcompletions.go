// Package chatcompletions is the agent's adapter for OpenAI's Chat
// Completions API (ADR 40), named for the wire format: BaseURL can point it
// at any compatible endpoint.
//   - no temperature, top_p or other sampling parameters, and no forced
//     tool_choice: the model's defaults, as with every provider;
//   - max_completion_tokens, not the deprecated max_tokens;
//   - strict function tools: the neutral schema is already in the strict
//     dialect (every property required, an optional one nullable, closed
//     objects, no bounds), and well inside the documented limits. Strict
//     is the model's promise, not a check: the tools parse every call
//     themselves, and a bad one gets an error result;
//   - a refusal, a content filter, a cut reply with nothing usable and any
//     non-2xx fail over, except a 400 or 422 about the request itself; a
//     429 for exhausted quota is out of credits.
//
// The transcript is append-only and replayed byte for byte: OpenAI caches
// prompt prefixes, and an unchanged prefix is what hits the cache. The
// system prompt is sent first on every request and never stored.
package chatcompletions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/shared"

	"shield/internal/agent/llm"
)

// ID is the provider id clients send.
const ID = "openai"

const (
	defaultMaxTokens  = 4096
	defaultMaxRetries = 1
	// defaultStepTimeout leaves room in the 90 s turn for another provider
	// when one model call hangs.
	defaultStepTimeout = 45 * time.Second
	// maxRetryWait is the longest Retry-After worth waiting out.
	maxRetryWait = 3 * time.Second
)

// Options configure the provider. APIKey and Model are required.
type Options struct {
	APIKey  string
	BaseURL string // another compatible endpoint, or a stub server in tests
	Model   string
	// ReasoningEffort is sent only when set, for reasoning models.
	ReasoningEffort string
	MaxTokens       int64 // max_completion_tokens per step
	MaxRetries      int   // the SDK's own, on 408, 409, 429 and 5xx; negative for none
	// StepTimeout bounds one model call with its retries.
	StepTimeout time.Duration
	HTTPClient  *http.Client
}

// Provider is OpenAI's Chat Completions API.
type Provider struct {
	client openai.Client
	opts   Options
}

// New builds the provider.
func New(o Options) (*Provider, error) {
	if o.APIKey == "" {
		return nil, errors.New("chatcompletions: no API key")
	}
	if o.Model == "" {
		return nil, errors.New("chatcompletions: no model")
	}
	switch shared.ReasoningEffort(o.ReasoningEffort) {
	case "", shared.ReasoningEffortNone, shared.ReasoningEffortMinimal, shared.ReasoningEffortLow, shared.ReasoningEffortMedium,
		shared.ReasoningEffortHigh, shared.ReasoningEffortXhigh, shared.ReasoningEffortMax:
	default:
		return nil, fmt.Errorf("chatcompletions: reasoning effort %q", o.ReasoningEffort)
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
		if strings.HasPrefix(o.BaseURL, "http://") {
			// A local stub. The SDK still refuses plain HTTP to anything
			// but a loopback address, and sends the key nowhere else.
			opts = append(opts, option.WithUnsafeAllowHTTP())
		}
	}
	if o.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(o.HTTPClient))
	}
	o.APIKey = "" // the client has it
	return &Provider{client: openai.NewClient(opts...), opts: o}, nil
}

// noLongWaits turns off the SDK's retry when the API asks for a longer wait
// than maxRetryWait: failing over is faster.
func noLongWaits(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	res, err := next(req)
	if res == nil {
		return nil, err
	}
	if llm.TooLongToWait(res.Header, maxRetryWait) {
		res.Header.Set("X-Should-Retry", "false")
	}
	return res, err
}

func (p *Provider) ID() string    { return ID }
func (p *Provider) Model() string { return p.opts.Model }
func (p *Provider) Label() string { return "OpenAI" }

// NewSession resumes from a transcript this provider saved: a JSON array
// of messages exactly as they were sent, without the system prompt.
func (p *Provider) NewSession(system string, native json.RawMessage) (llm.Session, error) {
	s := &session{p: p, system: system}
	if len(native) > 0 {
		if err := json.Unmarshal(native, &s.msgs); err != nil {
			return nil, fmt.Errorf("chatcompletions: transcript: %w", err)
		}
	}
	return s, nil
}

type session struct {
	p      *Provider
	system string
	msgs   []json.RawMessage // each message as first sent
}

// add stores a message as the bytes every later request sends.
func (s *session) add(m openai.ChatCompletionMessageParamUnion) {
	b, err := json.Marshal(m)
	if err != nil { // only a param the SDK cannot encode, which ours never are
		panic(fmt.Sprintf("chatcompletions: encode message: %v", err))
	}
	s.msgs = append(s.msgs, b)
}

func (s *session) AddUser(text string) { s.add(openai.UserMessage(text)) }

// AddToolResults answers each call with a tool message; the note follows as
// a user message. Chat Completions has no error flag on a result: the
// content already says {"error": ...}.
func (s *session) AddToolResults(results []llm.ToolResult, note string) {
	for _, r := range results {
		s.add(openai.ToolMessage(r.Content, r.CallID))
	}
	if note != "" {
		s.AddUser(note)
	}
}

func (s *session) Native() (json.RawMessage, error) {
	if s.msgs == nil {
		return json.RawMessage("[]"), nil
	}
	return json.Marshal(s.msgs)
}

func (s *session) params(tools []llm.ToolSpec) openai.ChatCompletionNewParams {
	o := &s.p.opts
	msgs := make([]openai.ChatCompletionMessageParamUnion, 0, len(s.msgs)+1)
	msgs = append(msgs, openai.SystemMessage(s.system))
	for _, raw := range s.msgs {
		msgs = append(msgs, param.Override[openai.ChatCompletionMessageParamUnion](raw))
	}
	return openai.ChatCompletionNewParams{
		Model:               o.Model,
		Messages:            msgs,
		MaxCompletionTokens: openai.Int(o.MaxTokens),
		ReasoningEffort:     shared.ReasoningEffort(o.ReasoningEffort), // left out when empty
		StreamOptions:       openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
		Tools:               renderTools(tools),
	}
}

// renderTools offers the registry's tools as strict functions.
func renderTools(specs []llm.ToolSpec) []openai.ChatCompletionToolUnionParam {
	if len(specs) == 0 {
		return nil
	}
	out := make([]openai.ChatCompletionToolUnionParam, 0, len(specs))
	for i := range specs {
		spec := &specs[i]
		out = append(out, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name:        spec.Name,
			Description: openai.String(spec.Description),
			Strict:      openai.Bool(true),
			Parameters:  spec.Input.JSONSchema(),
		}))
	}
	return out
}

// Step streams one model call. On any error the transcript is left as it
// was, so a failed step can be retried elsewhere.
func (s *session) Step(turn context.Context, tools []llm.ToolSpec, onText func(string)) (llm.StepResult, error) {
	ctx, cancel := context.WithTimeout(turn, s.p.opts.StepTimeout)
	defer cancel()
	stream := s.p.client.Chat.Completions.NewStreaming(ctx, s.params(tools))
	defer func() { _ = stream.Close() }()

	var (
		acc    openai.ChatCompletionAccumulator
		writes int64 // the accumulator drops cache_write_tokens; summed here
	)
	for stream.Next() {
		chunk := stream.Current()
		writes += chunk.Usage.PromptTokensDetails.CacheWriteTokens
		if !acc.AddChunk(chunk) {
			return llm.StepResult{Usage: usage(&acc.Usage, writes)}, fmt.Errorf("%w: openai stream: a chunk out of order", llm.ErrUnavailable)
		}
		for i := range chunk.Choices {
			if c := &chunk.Choices[i]; c.Index == 0 && c.Delta.Content != "" && onText != nil {
				onText(c.Delta.Content)
			}
		}
	}
	res := llm.StepResult{Usage: usage(&acc.Usage, writes)}
	if err := stream.Err(); err != nil {
		return res, classify(turn, err)
	}
	if len(acc.Choices) == 0 { // a missing finish reason fails below
		return res, fmt.Errorf("%w: openai: the stream ended before the reply did", llm.ErrUnavailable)
	}
	choice := &acc.Choices[0]
	if choice.Message.Refusal != "" || choice.FinishReason == "content_filter" {
		return res, fmt.Errorf("%w: openai: %s", llm.ErrRefused, choice.FinishReason)
	}

	// The calls run are the calls stored: one list for both, so a result
	// never answers a call the transcript lacks.
	reply := openai.ChatCompletionAssistantMessageParam{}
	if strings.TrimSpace(choice.Message.Content) != "" {
		res.Text = choice.Message.Content
		reply.Content.OfString = openai.String(res.Text)
	}
	for i := range choice.Message.ToolCalls {
		tc := &choice.Message.ToolCalls[i]
		if tc.Type != "" && tc.Type != "function" || tc.ID == "" || tc.Function.Name == "" {
			return res, fmt.Errorf("%w: openai: a tool call without id or name", llm.ErrUnavailable)
		}
		reply.ToolCalls = append(reply.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
				ID:       tc.ID,
				Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: tc.Function.Name, Arguments: tc.Function.Arguments},
			},
		})
		input := tc.Function.Arguments
		if strings.TrimSpace(input) == "" {
			input = "{}"
		}
		res.Calls = append(res.Calls, llm.ToolCall{ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(input)})
	}

	switch choice.FinishReason {
	case "stop", "tool_calls", "function_call":
		// A call needs its result whatever the finish reason says.
		res.Stop = llm.StopDone
		if len(res.Calls) > 0 {
			res.Stop = llm.StopToolUse
		}
	case "length":
		// A cut answer with text is kept; a cut tool call, or a reply
		// reasoning spent entirely, is another provider's to try.
		if res.Text == "" || len(res.Calls) > 0 {
			return res, fmt.Errorf("%w: openai: length", llm.ErrTruncated)
		}
		res.Stop = llm.StopDone
	default:
		return res, fmt.Errorf("%w: openai: finish reason %q", llm.ErrUnavailable, choice.FinishReason)
	}
	if res.Text != "" || len(res.Calls) > 0 {
		s.add(openai.ChatCompletionMessageParamUnion{OfAssistant: &reply})
	} // else it said nothing: no empty assistant message in the transcript
	return res, nil
}

// usage splits prompt_tokens into its three billed parts: each input token
// is billed at the uncached, cached-read or cache-write rate, never two
// (OpenAI's prompt caching guide). writes is cache_write_tokens, which the
// SDK's accumulator does not keep.
func usage(u *openai.CompletionUsage, writes int64) llm.Usage {
	cached := u.PromptTokensDetails.CachedTokens
	return llm.Usage{
		InputTokens: max(0, u.PromptTokens-cached-writes), OutputTokens: u.CompletionTokens,
		CacheReadTokens: cached, CacheWriteTokens: writes,
	}
}

// classify maps an API error to a failover class. Every non-2xx fails over
// except a 400 or 422 about the request itself: another provider would not
// fix the code that sent it. Only the turn's own end is not the provider's
// failure: a dial or step timeout is.
func classify(turn context.Context, err error) error {
	if turn.Err() != nil {
		return turn.Err()
	}
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		return fmt.Errorf("%w: openai: %w", llm.ErrUnavailable, err)
	}
	status := apiErr.StatusCode
	detail := apiErr.Type
	if apiErr.Code != "" {
		detail += "/" + apiErr.Code
	}
	if apiErr.Message != "" {
		detail += ": " + apiErr.Message
	}
	switch {
	case status == http.StatusPaymentRequired, apiErr.Code == "insufficient_quota", apiErr.Type == "insufficient_quota":
		return fmt.Errorf("%w: openai %d: %s", llm.ErrOutOfCredits, status, detail)
	case apiErr.Code == "context_length_exceeded":
		return fmt.Errorf("%w: openai %d: %s", llm.ErrTruncated, status, detail)
	case status == http.StatusBadRequest, status == http.StatusUnprocessableEntity:
		return fmt.Errorf("openai %d: %s", status, detail)
	default: // 401, 403, 404 (a retired model), 408, 409, 413, 429, 5xx
		return fmt.Errorf("%w: openai %d: %s", llm.ErrUnavailable, status, detail)
	}
}
