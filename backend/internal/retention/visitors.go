package retention

import (
	"context"
	"log/slog"
	"time"

	"shield/internal/metrics"
)

// VisitorStore is what the visitor task deletes through.
type VisitorStore interface {
	PurgeVisitorKeys(ctx context.Context, before time.Time) (int, error)
}

// VisitorTask deletes the visitor count's salts and marks once their UTC
// day is over (ADR 42), hourly: a finished day's marks cannot be added to,
// and without its salt none can be matched to a browser again. The daily
// totals stay.
type VisitorTask struct {
	store  VisitorStore
	logger *slog.Logger
	now    func() time.Time
}

// NewVisitors builds the task.
func NewVisitors(store VisitorStore, logger *slog.Logger) *VisitorTask {
	return &VisitorTask{store: store, logger: logger, now: time.Now}
}

// Name implements ingest.Task.
func (*VisitorTask) Name() string { return "visitor-retention" }

// Interval implements ingest.Task.
func (*VisitorTask) Interval() time.Duration { return interval }

// Run deletes the salts and marks of the days before today (UTC).
func (t *VisitorTask) Run(ctx context.Context) error {
	n, err := t.store.PurgeVisitorKeys(ctx, t.now().UTC().Truncate(24*time.Hour))
	metrics.RetentionDeleted.WithLabelValues("visitor_key").Add(float64(n))
	if err != nil {
		return err
	}
	if n > 0 {
		t.logger.Info("visitor retention", "rows", n)
	}
	return nil
}
