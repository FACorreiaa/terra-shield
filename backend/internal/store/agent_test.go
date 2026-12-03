package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"shield/internal/domain"
	"shield/internal/store"
	"shield/internal/testutil"
)

func TestAgentConversationLifecycle(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	repo := store.NewAgentRepository(pool)
	id := uuid.New()

	if _, err := repo.Acquire(ctx, id, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("acquire missing = %v", err)
	}
	c := domain.AgentConversation{ID: id, Provider: "anthropic", Model: "claude-haiku-5-5", Native: json.RawMessage(`[{"role":"user","a":1.0,"z":"\u0000"}]`), Summary: "User: hi\nAsk: hello\n\n", Turns: 1, ContextTokens: 1234}
	started := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	c.Events = []domain.AgentEvent{{ID: "e1", Type: domain.TypeFlood, Title: "Flood Warning: Tokyo", StartedAt: &started, UpdatedAt: started}}
	if err := repo.Save(ctx, &c, nil); err != nil {
		t.Fatal(err)
	}

	got, err := repo.Acquire(ctx, id, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "anthropic" || got.Turns != 1 || got.ContextTokens != 1234 || got.Summary != c.Summary || string(got.Native) != string(c.Native) {
		t.Errorf("round trip = %+v (native %s)", got, got.Native)
	}
	if !reflect.DeepEqual(got.Events, c.Events) {
		t.Errorf("events = %+v, want %+v", got.Events, c.Events)
	}
	if _, err := repo.Acquire(ctx, id, time.Minute); !errors.Is(err, domain.ErrConversationBusy) {
		t.Errorf("second acquire = %v, want busy", err)
	}
	if err := repo.Release(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, id, time.Minute); err != nil {
		t.Errorf("acquire after release = %v", err)
	}
	// Save ends the lease.
	c.Turns, c.Events = 2, append(c.Events, domain.AgentEvent{ID: "e2", UpdatedAt: started})
	if err := repo.Save(ctx, &c, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.Acquire(ctx, id, time.Minute); err != nil || got.Turns != 2 || len(got.Events) != 2 {
		t.Errorf("acquire after save = %+v %v", got, err)
	}
	// An expired lease is free.
	if _, err := pool.Exec(ctx, `UPDATE agent_conversations SET leased_until = now() - interval '1 second' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, id, time.Minute); err != nil {
		t.Errorf("acquire past an expired lease = %v", err)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, id, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("acquire deleted = %v", err)
	}
	// A turn that finishes after the user cleared the conversation does
	// not bring it back.
	c.Turns = 3
	if err := repo.Save(ctx, &c, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, id, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("cleared conversation came back: %v", err)
	}
}

func TestAgentHandOffReplacesTheOldOne(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	repo := store.NewAgentRepository(pool)
	conv := func(turns int) domain.AgentConversation {
		return domain.AgentConversation{ID: uuid.New(), Provider: "anthropic", Model: "m", Native: json.RawMessage(`[]`), Turns: turns}
	}
	old, next := conv(1), conv(1)
	if err := repo.Save(ctx, &old, nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, &next, &old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, old.ID, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("old conversation: %v", err)
	}
	if _, err := repo.Acquire(ctx, next.ID, time.Minute); err != nil {
		t.Errorf("new conversation: %v", err)
	}
	// Cleared during the turn that would have replaced it.
	if err := repo.Delete(ctx, next.ID); err != nil {
		t.Fatal(err)
	}
	last := conv(1)
	if err := repo.Save(ctx, &last, &next.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Acquire(ctx, last.ID, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a cleared conversation came back as a new one: %v", err)
	}
}

func TestAgentRetention(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	repo := store.NewAgentRepository(pool)
	old, held, fresh := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{old, held, fresh} {
		if err := repo.Save(ctx, &domain.AgentConversation{ID: id, Provider: "anthropic", Model: "m", Native: json.RawMessage(`[]`)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE agent_conversations SET updated_at = now() - interval '25 hours' WHERE id = ANY($1)`, []uuid.UUID{old, held}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE agent_conversations SET leased_until = now() + interval '1 minute' WHERE id = $1`, held); err != nil {
		t.Fatal(err)
	}
	// Past retention, not yet purged: already gone for a client.
	if _, err := repo.Acquire(ctx, old, time.Minute); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("acquire expired = %v", err)
	}
	n, err := repo.PurgeConversations(ctx, time.Now().Add(-domain.AgentRetention))
	if err != nil || n != 1 {
		t.Fatalf("purged %d %v, want 1 (the held one waits)", n, err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM agent_conversations`).Scan(&left); err != nil || left != 2 {
		t.Errorf("left %d %v", left, err)
	}
}

func TestAgentUsage(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	repo := store.NewAgentRepository(pool)
	day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	late := day.Add(23 * time.Hour)
	for _, u := range []domain.AgentUsage{
		{Day: day, Provider: "anthropic", Model: "m", InputTokens: 100, CostMicros: 700},
		{Day: late, Provider: "anthropic", Model: "m", OutputTokens: 10, CostMicros: 300},
		{Day: day, Provider: "gemini", Model: "g", CostMicros: 50},
		{Day: day.AddDate(0, 0, -1), Provider: "anthropic", Model: "m", CostMicros: 9999},
	} {
		if err := repo.AddUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	spent, err := repo.SpentMicros(ctx, day)
	if err != nil || spent != 1050 {
		t.Errorf("spent %d %v, want 1050", spent, err)
	}
	var attempts int
	var in, out int64
	if err := pool.QueryRow(ctx, `SELECT attempts, input_tokens, output_tokens FROM agent_usage WHERE day = $1 AND provider = 'anthropic'`, day).Scan(&attempts, &in, &out); err != nil || attempts != 2 || in != 100 || out != 10 {
		t.Errorf("row = %d %d %d %v", attempts, in, out, err)
	}
	if none, err := repo.SpentMicros(ctx, day.AddDate(0, 0, 5)); err != nil || none != 0 {
		t.Errorf("empty day = %d %v", none, err)
	}
}
