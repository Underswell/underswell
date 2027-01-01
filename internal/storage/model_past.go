package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ModelPast is a proof as the list shows it. Result is "" while it is under way, and At is then its start.
type ModelPast struct {
	ID, Runtime, Name, Effort, Result, Words string
	At                                       time.Time
}

// ModelProofs reads the proof under way, if any, and the last five of each live row, the newest first.
func (r *SettledReader) ModelProofs(ctx context.Context) ([]ModelPast, error) {
	rows, err := r.pool.Query(ctx, "SELECT id::text, runtime, name, effort, coalesce(result, ''), coalesce(words, ''), coalesce(ended_at, started_at)"+
		" FROM (SELECT *, row_number() OVER (PARTITION BY row_id, ended_at IS NULL ORDER BY ended_at DESC) AS n FROM model_proofs) p"+
		" WHERE ended_at IS NULL OR n <= 5 AND EXISTS (SELECT 1 FROM model_rows m WHERE m.id = p.row_id AND m.removed_at IS NULL)"+
		" ORDER BY ended_at DESC NULLS FIRST")
	if err != nil {
		return nil, fmt.Errorf("read the proofs: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ModelPast])
	if err != nil {
		return nil, fmt.Errorf("read the proofs: %w", err)
	}
	return list, nil
}
