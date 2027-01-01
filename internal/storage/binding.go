package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// modelsLockKey is the advisory key of the list of models ("uwmodl"), the one of migration 038's trigger.
const modelsLockKey int64 = 129155797574764

// binding runs f, which reads the current assignment and binds a task to it, in one transaction that holds the list's
// lock shared from before that read: a removal, which takes it alone, comes before the read or after the commit. The
// errors of f and of the commit come back unwrapped.
func (s *EngineStore) binding(ctx context.Context, f func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", modelsLockKey); err != nil {
			return fmt.Errorf("lock the list of models: %w", err)
		}
		return f(tx)
	})
}

// boundRow is binding for a place that is one statement with one row.
func (s *EngineStore) boundRow(ctx context.Context, dest []any, sql string, args ...any) error {
	return s.binding(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(dest...) })
}
