// Package generatecontent is the agent's adapter for the Gemini API's
// generateContent (ADR 40), named for the wire format. Google now calls
// generateContent legacy but fully supported, with no shutdown date; it
// is stateless, so nothing about a conversation is kept on Google's side.
//   - no temperature, top_p, top_k or candidate count (ignored since
//     Gemini 3.6/3.5 Flash-Lite, an error in later models), no prefill (a
//     400), no tool config: the model chooses its tools;
//   - thought signatures are replayed exactly: every part is kept as it
//     arrived, in order, and a part carrying a signature is never merged
//     with another. Gemini 3 and later answer 400 when the first call of
//     a step comes back without its signature;
//   - every function response carries its call's name, and its id when
//     the call had one, all in one user turn in call order;
//   - one HTTP request per step: the SDK's automatic continuation is off.
package generatecontent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/genai"

	"shield/internal/agent/llm"
)

// ID is the provider id clients send.
const ID = "gemini"

const (
	defaultMaxTokens  = 4096 // thinking counts against it too
	defaultMaxRetries = 1
	maxRetries        = 3 // more would outlast a step
	// defaultStepTimeout leaves room in the 90 s turn for another provider
	// when one model call hangs.
	defaultStepTimeout = 45 * time.Second
	// apiVersion is v1beta: thinkingLevel is not in v1's reference.
	apiVersion = "v1beta"
	// defaultBaseURL is set here, not left to the SDK, which would take
	// GOOGLE_GEMINI_BASE_URL from the environment and send the key there.
	defaultBaseURL = "https://generativelanguage.googleapis.com/"
)

// Options configure the provider. APIKey and Model are required.
type Options struct {
	APIKey  string
	BaseURL string // a stub server in tests
	Model   string
	// ThinkingLevel is sent only when set (minimal, low, medium, high,
	// xhigh). Google advises medium or more for tool use on Flash-Lite.
	ThinkingLevel string
	MaxTokens     int32 // maxOutputTokens per step, thinking included
	MaxRetries    int   // on 408, 429 and 5xx, a short wait apart; negative for none
	// StepTimeout bounds one model call with its retries.
	StepTimeout time.Duration
	HTTPClient  *http.Client
}

// Provider is the Gemini API.
type Provider struct {
	client *genai.Client
	opts   Options
	level  genai.ThinkingLevel
}

// New builds the provider. The key, backend and host are explicit, so the
// SDK's own environment variables (GOOGLE_API_KEY, GOOGLE_GENAI_USE_VERTEXAI,
// GOOGLE_GEMINI_BASE_URL) cannot change which account or service it calls.
func New(o Options) (*Provider, error) {
	if o.APIKey == "" {
		return nil, errors.New("generatecontent: no API key")
	}
	if o.Model == "" {
		return nil, errors.New("generatecontent: no model")
	}
	var level genai.ThinkingLevel
	switch l := genai.ThinkingLevel(strings.ToUpper(o.ThinkingLevel)); l {
	case "":
	case genai.ThinkingLevelMinimal, genai.ThinkingLevelLow, genai.ThinkingLevelMedium, genai.ThinkingLevelHigh, genai.ThinkingLevelXhigh:
		level = l
	default:
		return nil, fmt.Errorf("generatecontent: thinking level %q", o.ThinkingLevel)
	}
	if o.MaxTokens <= 0 {
		o.MaxTokens = defaultMaxTokens
	}
	if o.MaxRetries == 0 {
		o.MaxRetries = defaultMaxRetries
	}
	if o.StepTimeout <= 0 {
		o.StepTimeout = defaultStepTimeout
	}
	if o.BaseURL == "" {
		o.BaseURL = defaultBaseURL
	}
	httpOpts := genai.HTTPOptions{BaseURL: o.BaseURL, APIVersion: apiVersion}
	if o.MaxRetries > 0 {
		// The SDK's own default is 5 attempts up to 60 s apart, longer than
		// a step. It does not read Retry-After, so the waits stay short.
		attempts, initial, maxDelay := int32(min(o.MaxRetries, maxRetries)+1), 0.5, 2.0
		httpOpts.RetryOptions = &genai.HTTPRetryOptions{Attempts: &attempts, InitialDelay: &initial, MaxDelay: &maxDelay}
	}
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey: o.APIKey, Backend: genai.BackendGeminiAPI, HTTPClient: o.HTTPClient, HTTPOptions: httpOpts,
	})
	if err != nil {
		return nil, fmt.Errorf("generatecontent: %w", err)
	}
	o.APIKey = "" // the client has it
	return &Provider{client: client, opts: o, level: level}, nil
}

func (p *Provider) ID() string    { return ID }
func (p *Provider) Model() string { return p.opts.Model }
func (p *Provider) Label() string { return "Gemini" }

// NewSession resumes from a transcript this provider saved: the contents
// exactly as sent, without the system instruction.
func (p *Provider) NewSession(system string, native json.RawMessage) (llm.Session, error) {
	s := &session{p: p, system: system, calls: map[string]pendingCall{}}
	if len(native) > 0 {
		if err := json.Unmarshal(native, &s.contents); err != nil {
			return nil, fmt.Errorf("generatecontent: transcript: %w", err)
		}
	}
	return s, nil
}

type pendingCall struct{ id, name string }

type session struct {
	p        *Provider
	system   string
	contents []*genai.Content
	// calls maps the loop's call ids to Gemini's own (often empty) and the
	// function name, for the responses of the last step.
	calls map[string]pendingCall
	order []string // the last step's call ids, in order
	steps int      // numbers the ids made up for calls without one
}

// AddUser adds text from the user. Right after tool results, or after a
// reply that was not kept, the last content is already the user's: the
// text joins it, so two user contents never follow each other.
func (s *session) AddUser(text string) {
	if n := len(s.contents); n > 0 && s.contents[n-1].Role == genai.RoleUser {
		s.contents[n-1].Parts = append(s.contents[n-1].Parts, &genai.Part{Text: text})
		return
	}
	s.contents = append(s.contents, &genai.Content{Role: genai.RoleUser, Parts: []*genai.Part{{Text: text}}})
}

// AddToolResults answers every call of the last step in one user content,
// in call order (interleaving calls and responses is a 400). The note
// follows as text in the same content.
func (s *session) AddToolResults(results []llm.ToolResult, note string) {
	byID := make(map[string]llm.ToolResult, len(results))
	for _, r := range results {
		byID[r.CallID] = r
	}
	parts := make([]*genai.Part, 0, len(s.order)+1)
	for _, id := range s.order {
		call := s.calls[id]
		r, ok := byID[id]
		if !ok {
			r = llm.ToolResult{Content: `{"error":"not run"}`, IsError: true}
		}
		parts = append(parts, &genai.Part{FunctionResponse: &genai.FunctionResponse{ID: call.id, Name: call.name, Response: responseObject(r)}})
	}
	s.order, s.calls = nil, map[string]pendingCall{}
	if note != "" {
		parts = append(parts, &genai.Part{Text: note})
	}
	s.contents = append(s.contents, &genai.Content{Role: genai.RoleUser, Parts: parts})
}

// responseObject is a tool result as the object a function response
// needs. Anything else is wrapped: under "error" for a failed call, as
// Google's function calling guide does, else under "result".
func responseObject(r llm.ToolResult) map[string]any {
	var obj map[string]any
	if err := json.Unmarshal([]byte(r.Content), &obj); err == nil && obj != nil {
		return obj
	}
	key := "result"
	if r.IsError {
		key = "error"
	}
	var v any
	if err := json.Unmarshal([]byte(r.Content), &v); err == nil {
		return map[string]any{key: v}
	}
	return map[string]any{key: r.Content}
}

func (s *session) Native() (json.RawMessage, error) {
	if s.contents == nil {
		return json.RawMessage("[]"), nil
	}
	return json.Marshal(s.contents)
}

func (s *session) config(tools []llm.ToolSpec) *genai.GenerateContentConfig {
	off := false
	cfg := &genai.GenerateContentConfig{
		SystemInstruction:     &genai.Content{Parts: []*genai.Part{{Text: s.system}}},
		MaxOutputTokens:       s.p.opts.MaxTokens,
		AutomaticContinuation: &off,
	}
	if s.p.level != "" {
		cfg.ThinkingConfig = &genai.ThinkingConfig{ThinkingLevel: s.p.level}
	}
	if len(tools) > 0 {
		decls := make([]*genai.FunctionDeclaration, 0, len(tools))
		for i := range tools {
			spec := &tools[i]
			// Optional parameters are left out of required rather than
			// made nullable: fewer branches for Gemini's decoder.
			decls = append(decls, &genai.FunctionDeclaration{Name: spec.Name, Description: spec.Description, ParametersJsonSchema: spec.Input.Plain()})
		}
		cfg.Tools = []*genai.Tool{{FunctionDeclarations: decls}}
	}
	return cfg
}

// Step streams one model call. On any error the transcript is left as it
// was, so a failed step can be retried elsewhere.
func (s *session) Step(turn context.Context, tools []llm.ToolSpec, onText func(string)) (llm.StepResult, error) {
	ctx, cancel := context.WithTimeout(turn, s.p.opts.StepTimeout)
	defer cancel()

	var (
		parts   []*genai.Part
		finish  genai.FinishReason
		blocked genai.BlockedReason
		meta    *genai.GenerateContentResponseUsageMetadata
	)
	for chunk, err := range s.p.client.Models.GenerateContentStream(ctx, s.p.opts.Model, s.contents, s.config(tools)) {
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return llm.StepResult{Usage: usage(meta)}, classify(turn, err)
		}
		if chunk.UsageMetadata != nil { // a running total: the last one counts
			meta = chunk.UsageMetadata
		}
		if chunk.PromptFeedback != nil && chunk.PromptFeedback.BlockReason != "" && chunk.PromptFeedback.BlockReason != genai.BlockedReasonUnspecified {
			blocked = chunk.PromptFeedback.BlockReason
		}
		if len(chunk.Candidates) == 0 || chunk.Candidates[0] == nil {
			continue
		}
		c := chunk.Candidates[0]
		if c.FinishReason != "" && c.FinishReason != genai.FinishReasonUnspecified {
			finish = c.FinishReason
		}
		if c.Content == nil {
			continue
		}
		for _, part := range c.Content.Parts {
			if part == nil {
				continue
			}
			if part.Text != "" && !part.Thought && onText != nil {
				onText(part.Text)
			}
			parts = appendPart(parts, part)
		}
	}
	res := llm.StepResult{Usage: usage(meta)}
	if blocked != "" {
		return res, fmt.Errorf("%w: gemini: prompt blocked (%s)", llm.ErrRefused, blocked)
	}
	var text strings.Builder
	for _, part := range parts {
		if part.Thought {
			continue
		}
		text.WriteString(part.Text)
		if fc := part.FunctionCall; fc != nil {
			if fc.Name == "" {
				return res, fmt.Errorf("%w: gemini: a function call without a name", llm.ErrUnavailable)
			}
			args := []byte("{}")
			if len(fc.Args) > 0 {
				b, err := json.Marshal(fc.Args)
				if err != nil {
					return res, fmt.Errorf("%w: gemini: function call arguments: %w", llm.ErrUnavailable, err)
				}
				args = b
			}
			id := fc.ID
			if id == "" { // the loop needs one; Gemini only echoes its own
				id = fmt.Sprintf("gemini-%d-%d", s.steps, len(res.Calls))
			}
			res.Calls = append(res.Calls, llm.ToolCall{ID: id, Name: fc.Name, Input: args})
		}
	}
	if strings.TrimSpace(text.String()) != "" {
		res.Text = text.String()
	}

	switch finish {
	case genai.FinishReasonStop:
		res.Stop = llm.StopDone
		if len(res.Calls) > 0 { // Gemini ends a step with calls with STOP
			res.Stop = llm.StopToolUse
		}
	case genai.FinishReasonMaxTokens:
		// A cut answer with text is kept; a cut call, or a reply thinking
		// spent entirely, is another provider's to try.
		if res.Text == "" || len(res.Calls) > 0 {
			return res, fmt.Errorf("%w: gemini: %s", llm.ErrTruncated, finish)
		}
		res.Stop = llm.StopDone
	case genai.FinishReasonSafety, genai.FinishReasonRecitation, genai.FinishReasonLanguage, genai.FinishReasonBlocklist,
		genai.FinishReasonProhibitedContent, genai.FinishReasonSPII, genai.FinishReasonImageSafety,
		genai.FinishReasonImageProhibitedContent, genai.FinishReasonModelArmor:
		return res, fmt.Errorf("%w: gemini: %s", llm.ErrRefused, finish)
	case genai.FinishReasonMissingThoughtSignature:
		// Our replay lost a signature: a bug here, not Google's outage.
		return res, fmt.Errorf("%w: gemini: a thought signature was not replayed (%s)", llm.ErrUnavailable, finish)
	default: // none (the stream ended early), MALFORMED_FUNCTION_CALL, TOO_MANY_TOOL_CALLS, OTHER, CONTINUATION, …
		return res, fmt.Errorf("%w: gemini: finish reason %s", llm.ErrUnavailable, finish)
	}

	if res.Text != "" || len(res.Calls) > 0 {
		s.contents = append(s.contents, &genai.Content{Role: genai.RoleModel, Parts: parts})
		s.order, s.calls = s.order[:0], map[string]pendingCall{}
		i := 0
		for _, part := range parts {
			if fc := part.FunctionCall; fc != nil && !part.Thought {
				s.order = append(s.order, res.Calls[i].ID)
				s.calls[res.Calls[i].ID] = pendingCall{id: fc.ID, name: fc.Name}
				i++
			}
		}
		s.steps++
	} // else it said nothing: no empty model turn, which would read as a prefill
	return res, nil
}

// appendPart adds a streamed part. A part with nothing in it (often the
// stream's last) is dropped: replayed, it would be an invalid request.
// Plain text joins the text before it unless either carries a thought
// signature: a signature stays on the exact part it came with.
func appendPart(parts []*genai.Part, p *genai.Part) []*genai.Part {
	if empty(p) {
		return parts
	}
	if n := len(parts); n > 0 && plainText(parts[n-1]) && plainText(p) && parts[n-1].Thought == p.Thought {
		last := *parts[n-1]
		last.Text += p.Text
		parts[n-1] = &last
		return parts
	}
	cp := *p
	return append(parts, &cp)
}

func empty(p *genai.Part) bool {
	return p.Text == "" && len(p.ThoughtSignature) == 0 && p.FunctionCall == nil && p.FunctionResponse == nil &&
		p.InlineData == nil && p.FileData == nil && p.ExecutableCode == nil && p.CodeExecutionResult == nil
}

func plainText(p *genai.Part) bool {
	return p.Text != "" && len(p.ThoughtSignature) == 0 && p.FunctionCall == nil && p.FunctionResponse == nil &&
		p.InlineData == nil && p.FileData == nil && p.ExecutableCode == nil && p.CodeExecutionResult == nil
}

// usage splits the prompt into its uncached and cached parts (the prompt
// count includes the cache). Thinking is billed as output. Implicit
// caching bills no writes.
func usage(m *genai.GenerateContentResponseUsageMetadata) llm.Usage {
	if m == nil {
		return llm.Usage{}
	}
	cached := int64(m.CachedContentTokenCount)
	return llm.Usage{
		InputTokens:     max(0, int64(m.PromptTokenCount)-cached) + int64(m.ToolUsePromptTokenCount),
		OutputTokens:    int64(m.CandidatesTokenCount) + int64(m.ThoughtsTokenCount),
		CacheReadTokens: cached,
	}
}

// classify maps an API error to a failover class. Every non-2xx fails over
// except a 400 about the request itself: another provider would not fix
// the code that sent it. A 400 about the key or the account's billing is
// the provider's, and fails over. Only the turn's own end is not the
// provider's failure.
func classify(turn context.Context, err error) error {
	if turn.Err() != nil {
		return turn.Err()
	}
	var apiErr genai.APIError
	if p := (*genai.APIError)(nil); errors.As(err, &p) && p != nil {
		apiErr = *p
	} else if !errors.As(err, &apiErr) {
		return fmt.Errorf("%w: gemini: %w", llm.ErrUnavailable, err)
	}
	detail := fmt.Sprintf("gemini %d %s: %s", apiErr.Code, apiErr.Status, apiErr.Message)
	switch {
	case apiErr.Code == http.StatusPaymentRequired:
		return fmt.Errorf("%w: %s", llm.ErrOutOfCredits, detail)
	case apiErr.Code == http.StatusBadRequest && (apiErr.Status == "FAILED_PRECONDITION" || reason(apiErr) == "API_KEY_INVALID"):
		return fmt.Errorf("%w: %s", llm.ErrUnavailable, detail)
	case apiErr.Code == http.StatusBadRequest:
		return errors.New(detail)
	default: // 401, 403, 404 (a retired model), 408, 429, 5xx
		return fmt.Errorf("%w: %s", llm.ErrUnavailable, detail)
	}
}

// reason is the google.rpc.ErrorInfo reason, if the error carries one.
func reason(e genai.APIError) string {
	for _, d := range e.Details {
		if r, ok := d["reason"].(string); ok && r != "" {
			return r
		}
	}
	return ""
}
