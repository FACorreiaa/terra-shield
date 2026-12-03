package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"shield/internal/domain"
	"shield/internal/store/agentdb"
)

// AgentRepository stores Ask's conversations and spend (ADR 40).
type AgentRepository struct {
	q   *agentdb.Queries
	now func() time.Time
}

// NewAgentRepository builds an AgentRepository on pool.
func NewAgentRepository(pool *pgxpool.Pool) *AgentRepository {
	return &AgentRepository{q: agentdb.New(pool), now: time.Now}
}

// Acquire loads a live conversation and leases it for one turn: ErrBusy
// when a turn holds it, domain.ErrNotFound when it is gone or past
// retention.
func (r *AgentRepository) Acquire(ctx context.Context, id uuid.UUID, lease time.Duration) (domain.AgentConversation, error) {
	now := r.now()
	row, err := r.q.AcquireConversation(ctx, agentdb.AcquireConversationParams{
		ID: id, LeasedUntil: ptr(now.Add(lease)), LiveAfter: now.Add(-domain.AgentRetention), Now: ptr(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		live, err := r.q.ConversationLive(ctx, agentdb.ConversationLiveParams{ID: id, LiveAfter: now.Add(-domain.AgentRetention)})
		if err != nil {
			return domain.AgentConversation{}, err
		}
		if live {
			return domain.AgentConversation{}, domain.ErrConversationBusy
		}
		return domain.AgentConversation{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.AgentConversation{}, err
	}
	var events []domain.AgentEvent
	if err := json.Unmarshal(row.Events, &events); err != nil {
		return domain.AgentConversation{}, fmt.Errorf("conversation events: %w", err)
	}
	return domain.AgentConversation{
		ID: row.ID, Provider: row.Provider, Model: row.Model, Native: row.Native,
		Summary: row.SummaryText, Events: events, Turns: int(row.Turns), ContextTokens: row.ContextTokens,
	}, nil
}

// Release ends a lease without saving.
func (r *AgentRepository) Release(ctx context.Context, id uuid.UUID) error {
	return r.q.ReleaseConversation(ctx, id)
}

// Save stores a conversation after a completed turn and ends its lease:
// the first turn creates it; a later one updates it only if it still
// exists, so one the user cleared during the turn stays cleared. replaces
// is the conversation c continues in a new one, or nil: it is deleted.
func (r *AgentRepository) Save(ctx context.Context, c *domain.AgentConversation, replaces *uuid.UUID) error {
	turns := int32(min(c.Turns, 1<<30))
	events := []byte("[]")
	if len(c.Events) > 0 {
		var err error
		if events, err = json.Marshal(c.Events); err != nil {
			return fmt.Errorf("conversation events: %w", err)
		}
	}
	if replaces != nil {
		_, err := r.q.ReplaceConversation(ctx, agentdb.ReplaceConversationParams{
			Replaces: *replaces, ID: c.ID, Provider: c.Provider, Model: c.Model, Native: c.Native, SummaryText: c.Summary,
			Events: events, Turns: turns, ContextTokens: c.ContextTokens, Now: r.now(),
		})
		return err
	}
	if c.Turns <= 1 {
		return r.q.InsertConversation(ctx, agentdb.InsertConversationParams{
			ID: c.ID, Provider: c.Provider, Model: c.Model, Native: c.Native, SummaryText: c.Summary,
			Events: events, Turns: turns, ContextTokens: c.ContextTokens, Now: r.now(),
		})
	}
	_, err := r.q.UpdateConversation(ctx, agentdb.UpdateConversationParams{
		ID: c.ID, Native: c.Native, SummaryText: c.Summary, Events: events, Turns: turns, ContextTokens: c.ContextTokens, Now: r.now(),
	})
	return err
}

// Delete removes a conversation; a missing one is not an error.
func (r *AgentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.q.DeleteConversation(ctx, id)
}

// PurgeConversations deletes conversations idle since before, except one a
// turn still holds.
func (r *AgentRepository) PurgeConversations(ctx context.Context, before time.Time) (int, error) {
	n, err := r.q.PurgeConversations(ctx, agentdb.PurgeConversationsParams{Before: before, Now: ptr(r.now())})
	return int(n), err
}

// AddUsage records what one provider attempt cost.
func (r *AgentRepository) AddUsage(ctx context.Context, u domain.AgentUsage) error {
	return r.q.AddAgentUsage(ctx, agentdb.AddAgentUsageParams{
		Day: date(u.Day), Provider: u.Provider, Model: u.Model,
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheReadTokens: u.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens, CostMicros: u.CostMicros,
	})
}

// SpentMicros is the spend recorded for a UTC day.
func (r *AgentRepository) SpentMicros(ctx context.Context, day time.Time) (int64, error) {
	return r.q.SpentMicros(ctx, date(day))
}

func date(t time.Time) pgtype.Date {
	y, m, d := t.UTC().Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func ptr[T any](v T) *T { return &v }
