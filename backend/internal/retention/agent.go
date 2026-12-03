package retention

import (
	"context"
	"log/slog"
	"time"

	"shield/internal/domain"
	"shield/internal/metrics"
)

// AgentStore is what the agent task deletes through.
type AgentStore interface {
	PurgeConversations(ctx context.Context, before time.Time) (int, error)
}

// AgentTask deletes Ask conversations idle past domain.AgentRetention
// (ADR 40), hourly. A conversation is already refused once past it; this
// only frees the rows.
type AgentTask struct {
	store  AgentStore
	logger *slog.Logger
	now    func() time.Time
}

// NewAgent builds the task.
func NewAgent(store AgentStore, logger *slog.Logger) *AgentTask {
	return &AgentTask{store: store, logger: logger, now: time.Now}
}

// Name implements ingest.Task.
func (*AgentTask) Name() string { return "agent-retention" }

// Interval implements ingest.Task.
func (*AgentTask) Interval() time.Duration { return interval }

// Run deletes the idle conversations.
func (t *AgentTask) Run(ctx context.Context) error {
	n, err := t.store.PurgeConversations(ctx, t.now().Add(-domain.AgentRetention))
	metrics.RetentionDeleted.WithLabelValues("agent_conversation").Add(float64(n))
	if err != nil {
		return err
	}
	if n > 0 {
		t.logger.Info("agent retention", "conversations", n)
	}
	return nil
}
