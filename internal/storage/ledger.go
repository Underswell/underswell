package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/evidence"
)

// LedgerWriter is the single port that appends evidence (uw_ledger). Sequence
// and revision are assigned by the database.
type LedgerWriter struct{ pool *pgxpool.Pool }

func NewLedgerWriter(pool *pgxpool.Pool) *LedgerWriter { return &LedgerWriter{pool: pool} }

// Append records one entry for an open attempt.
func (w *LedgerWriter) Append(ctx context.Context, attemptID string, e evidence.Entry) error {
	_, err := w.pool.Exec(ctx,
		`INSERT INTO ledger_entries (attempt_id, subject, kind, digest, payload) VALUES ($1, $2, $3, $4, $5)`,
		attemptID, e.Subject, e.Kind, e.Digest, string(e.Payload))
	if err != nil {
		switch code, _ := pgErrorCode(err); code {
		case "UW002":
			return fmt.Errorf("%w: %v", ErrAttemptClosed, err)
		case "UW003":
			return fmt.Errorf("%w: %v", ErrLedgerRule, err)
		}
		return fmt.Errorf("append ledger entry: %w", err)
	}
	return nil
}
