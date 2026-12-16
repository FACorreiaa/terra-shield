package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shield/internal/store/visitorsdb"
)

// VisitorRepository keeps the daily visitor count (ADR 42): each day's
// salt and marks until the day is over, and the totals for good.
type VisitorRepository struct {
	q *visitorsdb.Queries
}

// NewVisitorRepository builds a VisitorRepository on pool.
func NewVisitorRepository(pool *pgxpool.Pool) *VisitorRepository {
	return &VisitorRepository{q: visitorsdb.New(pool)}
}

// Salt returns day's salt, storing fresh as it when the day has none yet.
// Every caller on a day gets the same salt, whichever wrote it.
func (r *VisitorRepository) Salt(ctx context.Context, day time.Time, fresh []byte) ([]byte, error) {
	if err := r.q.InsertSalt(ctx, visitorsdb.InsertSaltParams{Day: date(day), Salt: fresh}); err != nil {
		return nil, fmt.Errorf("visitor salt: %w", err)
	}
	salt, err := r.q.GetSalt(ctx, date(day))
	if err != nil {
		return nil, fmt.Errorf("visitor salt: %w", err)
	}
	return salt, nil
}

// Mark records a browser's mark for day and reports whether it was new,
// that is, whether the day's total went up.
func (r *VisitorRepository) Mark(ctx context.Context, day time.Time, mark []byte) (bool, error) {
	n, err := r.q.MarkVisitor(ctx, visitorsdb.MarkVisitorParams{Day: date(day), Mark: mark})
	if err != nil {
		return false, fmt.Errorf("visitor mark: %w", err)
	}
	return n > 0, nil
}

// Visits sums the daily totals from since's day on.
func (r *VisitorRepository) Visits(ctx context.Context, since time.Time) (int64, error) {
	n, err := r.q.Visits(ctx, date(since))
	if err != nil {
		return 0, fmt.Errorf("visits: %w", err)
	}
	return n, nil
}

// PurgeVisitorKeys deletes the salts and marks of the days before before's
// day, which nothing can add to any more. It returns how many rows went.
func (r *VisitorRepository) PurgeVisitorKeys(ctx context.Context, before time.Time) (int, error) {
	salts, err := r.q.PurgeSalts(ctx, date(before))
	if err != nil {
		return 0, fmt.Errorf("purge visitor salts: %w", err)
	}
	marks, err := r.q.PurgeMarks(ctx, date(before))
	if err != nil {
		return int(salts), fmt.Errorf("purge visitor marks: %w", err)
	}
	return int(salts + marks), nil
}
