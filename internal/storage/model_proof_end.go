package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ProofEnd is how a proof ended. Nickname and Trains are for the row that a good proof of a new name adds.
type ProofEnd struct{ Result, Words, Nickname, Trains string }

// FinishProof writes the end of an open proof, once, and says whether it added a row: the proof worked and was
// asked for a name without a live row. A name that was removed gets a new row; the ended one stays ended. A
// proof of a row that was removed meanwhile adds nothing. ErrUnknown: no open proof has this id.
func (w *ModelListWriter) FinishProof(ctx context.Context, id string, end ProofEnd) (bool, error) {
	added := false
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", modelsLockKey); err != nil {
			return fmt.Errorf("lock the list of models: %w", err)
		}
		var runtime, name, by string
		var row *int64
		err := tx.QueryRow(ctx, "SELECT runtime, name, account_id::text, row_id FROM model_proofs WHERE id = $1 AND ended_at IS NULL",
			id).Scan(&runtime, &name, &by, &row)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnknown
		} else if err != nil {
			return fmt.Errorf("read the proof: %w", err)
		}
		// The row first: the end, written once, names it. With no nickname the name had its row when the proof was
		// asked: a model that was taken off meanwhile is not added again.
		if end.Result == "works" && row == nil && end.Nickname != "" {
			err = tx.QueryRow(ctx, "INSERT INTO model_rows (runtime, name, nickname, origin, place, trains, added_by)"+
				" SELECT $1, $2, $3, 'person', 1 + coalesce(max(place), 0), $4, $5 FROM model_rows WHERE runtime = $1"+
				" HAVING NOT EXISTS (SELECT 1 FROM model_rows WHERE name = $2 AND removed_at IS NULL) RETURNING id",
				runtime, name, end.Nickname, end.Trains, by).Scan(&row)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) { // no rows: an earlier proof added it
				return fmt.Errorf("add the model: %w", err)
			}
			added = err == nil
		}
		if _, err = tx.Exec(ctx, "UPDATE model_proofs SET ended_at = clock_timestamp(), result = $2, words = nullif($3, ''), row_id = $4"+
			" WHERE id = $1", id, end.Result, end.Words, row); err != nil {
			return fmt.Errorf("end the proof: %w", err)
		}
		return nil
	})
	return added && err == nil, err
}

// CutOpenProofs ends as cut what a server that died left open. Only the server that holds the engine's lock
// calls it.
func (w *ModelListWriter) CutOpenProofs(ctx context.Context) ([]string, error) {
	rows, err := w.pool.Query(ctx, "UPDATE model_proofs SET ended_at = clock_timestamp(), result = 'cut' WHERE ended_at IS NULL RETURNING id::text")
	if err != nil {
		return nil, fmt.Errorf("cut the open proofs: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("cut the open proofs: %w", err)
	}
	return ids, nil
}
