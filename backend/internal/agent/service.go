// Package agent is Shield's Ask agent (ADR 40): a provider-neutral loop
// over one tool registry, conversations kept 24 hours without identity,
// and failover to the next enabled provider in a new conversation.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
	"shield/internal/domain"
)

// Errors Start returns before anything streams; the HTTP layer maps them.
var (
	ErrBusy            = domain.ErrConversationBusy
	ErrResting         = errors.New("agent: daily budget spent")
	ErrNoProvider      = errors.New("agent: no provider enabled")
	ErrUnknownProvider = errors.New("agent: provider not enabled")
)

// Conversation is one stored conversation.
type Conversation = domain.AgentConversation

// Store keeps conversations and spend.
type Store interface {
	// Acquire loads a conversation and leases it for one turn. It returns
	// ErrBusy when another turn holds it, domain.ErrNotFound when it is
	// gone (expired or deleted).
	Acquire(ctx context.Context, id uuid.UUID, lease time.Duration) (Conversation, error)
	// Release ends a lease without saving.
	Release(ctx context.Context, id uuid.UUID) error
	// Save creates or updates a conversation and ends its lease. replaces
	// is the one c continues in a new conversation, or nil: it is deleted
	// with the save, so clearing c leaves nothing behind, and when the user
	// cleared it during the turn, c is not kept either.
	Save(ctx context.Context, c *Conversation, replaces *uuid.UUID) error
	// Delete removes a conversation; a missing one is not an error.
	Delete(ctx context.Context, id uuid.UUID) error
	// AddUsage records spend.
	AddUsage(ctx context.Context, u domain.AgentUsage) error
	// SpentMicros is the spend recorded for a UTC day.
	SpentMicros(ctx context.Context, day time.Time) (int64, error)
}

// Price is a model's price in USD per million tokens, which is micro-USD
// per token.
type Price struct {
	Input, Output, CacheRead, CacheWrite float64
}

func (p Price) cost(u llm.Usage) int64 {
	c := float64(u.InputTokens)*p.Input + float64(u.OutputTokens)*p.Output +
		float64(u.CacheReadTokens)*p.CacheRead + float64(u.CacheWriteTokens)*p.CacheWrite
	return int64(math.Ceil(c))
}

// Config sets the agent's limits. Zero values take the defaults.
type Config struct {
	Default          string   // provider id; the first of Order when empty
	Order            []string // failover order; enabled providers only
	MaxSteps         int      // model calls per turn
	TurnTimeout      time.Duration
	MaxTurns         int   // past it, the next turn continues in a new conversation
	MaxContextTokens int64 // likewise
	BudgetMicros     int64 // per UTC day; 0 means no cap
	Prices           map[string]Price
}

const (
	defaultMaxSteps    = 8
	defaultTurnTimeout = 90 * time.Second
	defaultMaxTurns    = 30
	// Haiku 5.5 costs more past 100K tokens than the budget counts, and a
	// turn grows its context after this check.
	defaultMaxContext  = 80_000
	leaseSlack         = 30 * time.Second
	bookkeepingTimeout = 5 * time.Second
)

// Service runs turns.
type Service struct {
	providers map[string]llm.Provider
	order     []string
	def       string
	reg       *tools.Registry
	store     Store
	cfg       Config
	now       func() time.Time
	log       *slog.Logger
}

// New builds the service. providers are the enabled ones.
func New(providers []llm.Provider, reg *tools.Registry, store Store, cfg Config, log *slog.Logger) (*Service, error) {
	s := &Service{providers: map[string]llm.Provider{}, reg: reg, store: store, cfg: cfg, now: time.Now, log: log}
	if log == nil {
		s.log = slog.Default()
	}
	for _, p := range providers {
		s.providers[p.ID()] = p
	}
	for _, id := range cfg.Order {
		if _, ok := s.providers[id]; ok && !slices.Contains(s.order, id) {
			s.order = append(s.order, id)
		}
	}
	for _, p := range providers { // enabled but unlisted: last
		if !slices.Contains(s.order, p.ID()) {
			s.order = append(s.order, p.ID())
		}
	}
	s.def = cfg.Default
	if s.def == "" && len(s.order) > 0 {
		s.def = s.order[0]
	}
	if _, ok := s.providers[s.def]; !ok && len(s.order) > 0 {
		// The default has no key: the first enabled one answers instead.
		s.log.Warn("agent: default provider not enabled", "default", s.def, "using", s.order[0])
		s.def = s.order[0]
	}
	if cfg.BudgetMicros > 0 {
		prices := maps.Clone(cfg.Prices)
		s.cfg.Prices = prices
		for _, id := range s.order {
			p := cfg.Prices[id]
			if p.Input <= 0 || p.Output <= 0 {
				return nil, fmt.Errorf("agent: provider %q has no price, so the daily budget could not count it", id)
			}
			// Without their own price, cached tokens count as plain input:
			// most input is cached, and free would hide it from the budget.
			if p.CacheRead <= 0 {
				p.CacheRead = p.Input
			}
			if p.CacheWrite <= 0 {
				p.CacheWrite = p.Input
			}
			prices[id] = p
		}
	}
	if s.cfg.MaxSteps <= 0 {
		s.cfg.MaxSteps = defaultMaxSteps
	}
	if s.cfg.TurnTimeout <= 0 {
		s.cfg.TurnTimeout = defaultTurnTimeout
	}
	if s.cfg.MaxTurns <= 0 {
		s.cfg.MaxTurns = defaultMaxTurns
	}
	if s.cfg.MaxContextTokens <= 0 {
		s.cfg.MaxContextTokens = defaultMaxContext
	}
	return s, nil
}

// ProviderInfo describes an enabled provider for GET /v1/agent.
type ProviderInfo struct {
	ID, Model, Label string
}

// Providers lists the enabled providers in failover order, and the default.
func (s *Service) Providers() ([]ProviderInfo, string) {
	out := make([]ProviderInfo, 0, len(s.order))
	for _, id := range s.order {
		p := s.providers[id]
		out = append(out, ProviderInfo{p.ID(), p.Model(), p.Label()})
	}
	return out, s.def
}

// Resting reports whether today's budget is spent.
func (s *Service) Resting(ctx context.Context) (bool, error) {
	if s.cfg.BudgetMicros <= 0 {
		return false, nil
	}
	spent, err := s.store.SpentMicros(ctx, day(s.now()))
	if err != nil {
		return false, err
	}
	return spent >= s.cfg.BudgetMicros, nil
}

// Delete removes a conversation.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error { return s.store.Delete(ctx, id) }

// Request is one user message.
type Request struct {
	ConversationID *uuid.UUID
	Provider       string          // "" for the server's default
	Message        string          // validated by the caller
	Context        json.RawMessage // the app's state, a JSON object validated by the caller
	Capabilities   []string
}

// Run is a turn ready to stream. Stream must be called exactly once.
type Run struct {
	s        *Service
	req      Request
	conv     Conversation
	provider llm.Provider
	earlier  string              // plain history to carry into a new conversation
	events   []domain.AgentEvent // citable events of the conversation it continues
	held     *uuid.UUID          // the leased conversation, released at the end
}

// Start checks the budget and the conversation and leases it. Its errors
// come before anything streams.
func (s *Service) Start(ctx context.Context, req Request) (*Run, error) {
	if len(s.order) == 0 {
		return nil, ErrNoProvider
	}
	if req.Provider != "" {
		if _, ok := s.providers[req.Provider]; !ok {
			return nil, ErrUnknownProvider
		}
	}
	resting, err := s.Resting(ctx)
	if err != nil {
		return nil, err
	}
	if resting {
		return nil, ErrResting
	}

	r := &Run{s: s, req: req}
	pick := s.def
	if req.Provider != "" {
		pick = req.Provider
	}
	if req.ConversationID != nil {
		c, err := s.store.Acquire(ctx, *req.ConversationID, s.cfg.TurnTimeout+leaseSlack)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			// Expired or deleted: start over, quietly.
		case err != nil:
			return nil, err
		default:
			id := c.ID
			r.held = &id
			p, enabled := s.providers[c.Provider]
			switch {
			case !enabled:
				// Its provider was turned off: continue with the default.
				r.earlier, r.events = c.Summary, c.Events
			case c.Turns >= s.cfg.MaxTurns || c.ContextTokens >= s.cfg.MaxContextTokens:
				// Grown too large: continue in a new one with the history.
				r.earlier, r.events, pick = c.Summary, c.Events, c.Provider
			default:
				r.conv, r.provider = c, p
			}
		}
	}
	if r.provider == nil {
		r.provider = s.providers[pick]
		r.conv = newConversation(r.provider, r.earlier, r.events)
	}
	return r, nil
}

// newConversation starts one, with the history and the citable events of
// the one it continues.
func newConversation(p llm.Provider, earlier string, events []domain.AgentEvent) Conversation {
	return Conversation{ID: uuid.New(), Provider: p.ID(), Model: p.Model(), Summary: earlier, Events: events}
}

// Stream runs the turn, failing over to the next enabled provider when one
// fails. It saves the conversation only when the turn completes: a turn
// that is stopped, times out or fails leaves the last completed one.
func (r *Run) Stream(ctx context.Context, emit Emit) {
	s := r.s
	defer func() {
		if r.held != nil {
			bctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bookkeepingTimeout)
			defer cancel()
			if err := s.store.Release(bctx, *r.held); err != nil {
				s.log.Warn("agent: release", "err", err)
			}
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, s.cfg.TurnTimeout)
	defer cancel()

	// Actions the client already applied are not sent again when a second
	// provider repeats them after a failover, until it does something else:
	// from then on the client's state is its own. Within one attempt a
	// repeat is meant: a layer set on, off and on again.
	applied, sent := map[string]int{}, map[string]int{}
	act := func(a tools.Action) error {
		ev := actionEvent(a.Type, a.Fields)
		b, _ := json.Marshal(ev.Data)
		key := string(b)
		if applied[key] > 0 {
			applied[key]--
			return nil
		}
		clear(applied)
		sent[key]++
		return emit(ev)
	}

	tried := map[string]bool{}
	streamed := false
	for {
		tried[r.provider.ID()] = true
		if err := emit(conversationEvent(r.conv.ID.String(), r.provider.ID(), r.provider.Model())); err != nil {
			return
		}
		res, err := r.attempt(ctx, act, emit)
		r.recordUsage(ctx, res.Usage)
		if res.Asked {
			// Visible, so the rate of empty replies can be watched.
			s.log.Info("agent: asked again after an empty reply", "provider", r.provider.ID(), "answered", err == nil)
		}
		streamed = streamed || res.Streamed
		if err == nil {
			return
		}

		switch {
		case errors.Is(err, errClient), ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded):
			return // the client left: nothing to say, nothing saved
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			_ = emit(errorEvent(CodeTimeout, errorMessages[CodeTimeout]))
			return
		case errors.Is(err, errSteps):
			_ = emit(errorEvent(CodeSteps, errorMessages[CodeSteps]))
			return
		case llm.Failover(err) || errors.Is(err, errEmpty):
			s.log.Warn("agent: provider failed", "provider", r.provider.ID(), "err", err)
			next := r.next(tried)
			if next == nil {
				_ = emit(errorEvent(CodeUnavailable, errorMessages[CodeUnavailable]))
				return
			}
			if streamed {
				if emit(resetEvent()) != nil {
					return
				}
				streamed = false
			}
			if emit(noticeEvent(next.ID())) != nil {
				return
			}
			for k, n := range sent {
				applied[k] += n
			}
			clear(sent)
			r.earlier = r.conv.Summary
			r.provider, r.conv = next, newConversation(next, r.earlier, r.conv.Events)
		default:
			s.log.Error("agent: turn failed", "provider", r.provider.ID(), "err", err)
			_ = emit(errorEvent(CodeInternal, errorMessages[CodeInternal]))
			return
		}
	}
}

// attempt runs the turn on the current provider and saves it on success.
func (r *Run) attempt(ctx context.Context, act func(tools.Action) error, emit Emit) (loopResult, error) {
	s := r.s
	sess, err := r.provider.NewSession(SystemPrompt, r.conv.Native)
	if err != nil {
		return loopResult{}, fmt.Errorf("agent: resume %s: %w", r.provider.ID(), err)
	}
	earlier := ""
	if r.conv.Turns == 0 {
		earlier = r.earlier
	}
	sess.AddUser(userMessage(s.now(), r.req.Context, earlier, r.req.Message))
	turn := tools.NewTurn(r.req.Capabilities, act, r.conv.Events...)

	res, err := runLoop(ctx, sess, s.reg, turn, s.cfg.MaxSteps, emit)
	if err != nil {
		return res, err
	}
	native, err := sess.Native()
	if err != nil {
		return res, fmt.Errorf("agent: transcript: %w", err)
	}
	c := r.conv
	c.Native, c.Turns = native, c.Turns+1
	c.Summary = appendSummary(c.Summary, r.req.Message, res.Text)
	c.ContextTokens = res.lastContext
	c.Events = turn.Events()
	// A client that left rolls the turn back. One that has the whole answer
	// keeps it, also when the deadline passes during the save.
	if errors.Is(ctx.Err(), context.Canceled) {
		return res, ctx.Err()
	}
	replaces := r.held
	if replaces != nil && *replaces == c.ID {
		replaces = nil
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bookkeepingTimeout)
	defer cancel()
	if err := s.store.Save(sctx, &c, replaces); err != nil {
		return res, fmt.Errorf("agent: save: %w", err)
	}
	r.held = nil // Save ended the lease, or deleted the one it replaces
	r.conv = c
	// Saved: a client that left at the very end changes nothing.
	_ = emit(doneEvent(turn.Citations(res.Text), r.provider.ID()))
	return res, nil
}

// next is the first enabled provider in failover order not tried yet.
func (r *Run) next(tried map[string]bool) llm.Provider {
	for _, id := range r.s.order {
		if !tried[id] {
			return r.s.providers[id]
		}
	}
	return nil
}

func (r *Run) recordUsage(ctx context.Context, u llm.Usage) {
	if u == (llm.Usage{}) {
		return
	}
	s := r.s
	rec := domain.AgentUsage{
		Day: day(s.now()), Provider: r.provider.ID(), Model: r.provider.Model(),
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheReadTokens: u.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens,
		CostMicros: s.cfg.Prices[r.provider.ID()].cost(u),
	}
	bctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bookkeepingTimeout)
	defer cancel()
	if err := s.store.AddUsage(bctx, rec); err != nil {
		s.log.Warn("agent: usage", "err", err)
	}
}

func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
