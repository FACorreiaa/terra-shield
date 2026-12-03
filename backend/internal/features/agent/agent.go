// Package agent mounts Ask (ADR 40, docs/agent.md): GET /v1/agent,
// POST /v1/agent/messages (one turn, as server-sent events) and DELETE
// /v1/agent/conversations/{id}.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"shield/internal/agent"
	"shield/internal/httpx"
	"shield/internal/server"
)

// Service is the agent the routes drive. *agent.Service is one.
type Service interface {
	Providers() ([]agent.ProviderInfo, string)
	Resting(ctx context.Context) (bool, error)
	Start(ctx context.Context, req agent.Request) (*agent.Run, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// Limits are what GET /v1/agent tells clients, and what the routes hold.
type Limits struct {
	TurnsPerHour int
	TurnsPerDay  int
	MaxSteps     int
	TurnTimeout  time.Duration
}

// Disclaimer stays next to every answer in both apps (docs/agent.md).
const Disclaimer = "Ask explains official sources; it does not replace them. Follow your local authorities."

const (
	maxMessageChars = 2000
	maxContextBytes = 16 * 1024
	maxCapabilities = 32
	// heartbeat keeps proxies from closing a turn that is thinking.
	heartbeat    = 15 * time.Second
	writeTimeout = 10 * time.Second
)

var providerPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// Feature mounts the routes.
type Feature struct {
	svc       Service // nil when the agent is not built (routes command)
	limits    Limits
	limiter   *limiter
	logger    *slog.Logger
	heartbeat time.Duration
}

// New builds the feature; svc may be nil.
func New(svc Service, limits Limits, logger *slog.Logger) *Feature {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Feature{
		svc: svc, limits: limits, limiter: newLimiter(limits.TurnsPerHour, limits.TurnsPerDay),
		logger: logger, heartbeat: heartbeat,
	}
}

// Name implements server.Feature.
func (*Feature) Name() string { return "agent" }

// Register implements server.Feature.
func (f *Feature) Register(r *server.Routes) error {
	r.V1.GET("/agent", f.info)
	r.V1.POST("/agent/messages", f.messages)
	r.V1.DELETE("/agent/conversations/:id", f.deleteConversation)
	return nil
}

func errOff() error {
	return &httpx.Error{Status: http.StatusServiceUnavailable, Code: "agent_off", Reason: "Ask is not available"}
}

func errResting() error {
	return &httpx.Error{Status: http.StatusServiceUnavailable, Code: "agent_resting", Reason: "Ask is resting until 00:00 UTC"}
}

type providerJSON struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	Label string `json:"label"`
}

type limitsJSON struct {
	MessageChars   int `json:"messageChars"`
	TurnsPerHour   int `json:"turnsPerHour"`
	TurnsPerDay    int `json:"turnsPerDay"`
	MaxSteps       int `json:"maxSteps"`
	TurnSeconds    int `json:"turnSeconds"`
	RetentionHours int `json:"retentionHours"`
}

type infoJSON struct {
	Providers       []providerJSON `json:"providers"`
	DefaultProvider string         `json:"defaultProvider"`
	Limits          limitsJSON     `json:"limits"`
	Disclaimer      string         `json:"disclaimer"`
}

func (f *Feature) info(c *echo.Context) error {
	if f.svc == nil {
		return errOff()
	}
	ps, def := f.svc.Providers()
	if len(ps) == 0 {
		return errOff()
	}
	resting, err := f.svc.Resting(c.Request().Context())
	if err != nil {
		return err
	}
	if resting {
		return errResting()
	}
	out := infoJSON{DefaultProvider: def, Disclaimer: Disclaimer, Limits: limitsJSON{
		MessageChars: maxMessageChars, TurnsPerHour: f.limits.TurnsPerHour, TurnsPerDay: f.limits.TurnsPerDay,
		MaxSteps: f.limits.MaxSteps, TurnSeconds: int(f.limits.TurnTimeout.Seconds()), RetentionHours: 24,
	}}
	for _, p := range ps {
		out.Providers = append(out.Providers, providerJSON(p))
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return httpx.JSON(c, http.StatusOK, out)
}

type messageJSON struct {
	ConversationID *string         `json:"conversationId"`
	Provider       *string         `json:"provider"`
	Message        string          `json:"message"`
	Context        json.RawMessage `json:"context"`
	Capabilities   []string        `json:"capabilities"`
}

// knownCapabilities are the actions docs/agent.md defines; others are
// dropped, so a newer client works with an older server.
var knownCapabilities = []string{
	"map.fit", "map.flyTo", "filters.set", "event.open", "country.open", "events.highlight",
	"layer.set:detections", "layer.set:conflicts", "layer.set:flights", "layer.set:bases", "layer.set:historic",
}

// parseMessage validates the body; every problem is a 400 naming it.
func parseMessage(c *echo.Context) (agent.Request, error) {
	var in messageJSON
	dec := json.NewDecoder(c.Request().Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return agent.Request{}, httpx.BadRequest("body must be a JSON message: " + err.Error())
	}
	// Also reads the body to its end, which lets the server notice a client
	// that leaves during the turn.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return agent.Request{}, httpx.BadRequest("body must be one JSON message")
	}
	var req agent.Request
	if in.ConversationID != nil && *in.ConversationID != "" {
		id, err := uuid.Parse(*in.ConversationID)
		if err != nil {
			return req, httpx.BadRequest("conversationId must be a UUID")
		}
		req.ConversationID = &id
	}
	if in.Provider != nil && *in.Provider != "" {
		if !providerPattern.MatchString(*in.Provider) {
			return req, httpx.BadRequest("provider must be a provider id from GET /v1/agent")
		}
		req.Provider = *in.Provider
	}
	msg := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1 // control characters say nothing, and the store refuses NUL
		}
		return r
	}, in.Message))
	if n := utf8.RuneCountInString(msg); n == 0 || n > maxMessageChars || !utf8.ValidString(msg) {
		return req, httpx.BadRequest("message must be 1 to " + strconv.Itoa(maxMessageChars) + " characters")
	}
	req.Message = msg
	if ctx := bytes.TrimSpace(in.Context); len(ctx) > 0 && string(ctx) != "null" {
		if len(ctx) > maxContextBytes {
			return req, httpx.BadRequest("context must be at most 16 KB: send saved regions as name and bbox only")
		}
		if ctx[0] != '{' {
			return req, httpx.BadRequest("context must be a JSON object")
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, ctx); err != nil {
			return req, httpx.BadRequest("context must be a JSON object")
		}
		req.Context = compact.Bytes()
	}
	if len(in.Capabilities) > maxCapabilities {
		return req, httpx.BadRequest("capabilities lists at most 32 actions")
	}
	for _, s := range in.Capabilities {
		if slices.Contains(knownCapabilities, s) && !slices.Contains(req.Capabilities, s) {
			req.Capabilities = append(req.Capabilities, s)
		}
	}
	return req, nil
}

func (f *Feature) messages(c *echo.Context) error {
	if f.svc == nil {
		return errOff()
	}
	// JSON only: a cross-site form or text/plain POST needs no CORS
	// preflight, so it could spend a visitor's turns and the day's budget.
	if mt, _, _ := mime.ParseMediaType(c.Request().Header.Get("Content-Type")); mt != "application/json" {
		return &httpx.Error{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Reason: "send the message as application/json"}
	}
	req, err := parseMessage(c)
	if err != nil {
		return err
	}
	ip := clientKey(c.RealIP())
	switch v, wait := f.limiter.take(ip); v {
	case busy:
		return tooMany(c, "turn_running", "one question at a time: wait for the answer, or stop it", wait)
	case hourly:
		return tooMany(c, "turn_limit", "too many questions this hour; try again later", wait)
	case daily:
		return tooMany(c, "turn_limit", "too many questions today; try again tomorrow", wait)
	}

	ctx, cancel := context.WithCancel(c.Request().Context())
	defer cancel()
	run, err := f.svc.Start(ctx, req)
	if err != nil {
		f.limiter.refund(ip)
		switch {
		case errors.Is(err, agent.ErrBusy):
			return &httpx.Error{Status: http.StatusConflict, Code: "conversation_busy", Reason: "this conversation is still answering"}
		case errors.Is(err, agent.ErrUnknownProvider):
			return &httpx.Error{Status: http.StatusBadRequest, Code: "provider_off", Reason: "that provider is not available; see GET /v1/agent"}
		case errors.Is(err, agent.ErrNoProvider):
			return errOff()
		case errors.Is(err, agent.ErrResting):
			return errResting()
		}
		return err
	}
	defer f.limiter.done(ip)

	sse := httpx.StartSSE(c.Response(), writeTimeout)
	// The heartbeat must be gone before the handler returns: nothing may
	// write to the response after that.
	hbCtx, stopHB := context.WithCancel(ctx)
	hbDone := make(chan struct{})
	defer func() { stopHB(); <-hbDone }()
	go func() {
		defer close(hbDone)
		t := time.NewTicker(f.heartbeat)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				if sse.Comment("ping") != nil {
					cancel() // the client is gone: stop the turn, and its cost
					return
				}
			}
		}
	}()

	run.Stream(ctx, func(e agent.Event) error {
		data, err := json.Marshal(e.Data)
		if err != nil {
			return err
		}
		return sse.Event(e.Name, data)
	})
	return nil // headers are sent; the turn reported its own end
}

func tooMany(c *echo.Context, code, reason string, wait time.Duration) error {
	secs := max(1, int(wait.Round(time.Second).Seconds()))
	c.Response().Header().Set("Retry-After", strconv.Itoa(secs))
	return &httpx.Error{Status: http.StatusTooManyRequests, Code: code, Reason: reason}
}

func (f *Feature) deleteConversation(c *echo.Context) error {
	if f.svc == nil {
		return errOff()
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return httpx.BadRequest("id must be a conversation id")
	}
	if err := f.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
