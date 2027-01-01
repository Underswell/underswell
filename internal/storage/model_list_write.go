package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ModelListWriter is the port that changes the person's list of models, as uw_ledger.
type ModelListWriter struct{ pool *pgxpool.Pool }

// NewModelListWriterOf is the list's write port over the API's uw_ledger pool.
func NewModelListWriterOf(d *DecisionDB) *ModelListWriter { return &ModelListWriter{pool: d.pool} }

// ErrRemovedBefore: the name's row was removed already; Remove gives that row beside it.
var ErrRemovedBefore = errors.New("the model was removed before")

// Remove ends the live row of a name: the row stays, with who and when, and can no longer be chosen. It is a
// *ModelInUseError while the name holds anywhere and ErrUnknown when there is no live row. It holds the list's lock
// alone, so no task binds the name between the reading and the end. unit is the unit's own model, "" for none: it
// is never removed, with or without an assignment stored. A job and a desk read what they use when they start and
// never again: they hold nothing.
func (w *ModelListWriter) Remove(ctx context.Context, name, accountID, unit string, steps Steps) (ModelRow, error) {
	var row ModelRow
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", modelsLockKey); err != nil {
			return fmt.Errorf("lock the list of models: %w", err)
		}
		rows, err := tx.Query(ctx, "SELECT coalesce(task_id::text, ''), product_input, entries, phases FROM model_holders($1) ORDER BY 1", name)
		if err != nil {
			return fmt.Errorf("read where the model is used: %w", err)
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[holder])
		if err != nil {
			return fmt.Errorf("read where the model is used: %w", err)
		}
		use := &ModelInUseError{Name: name, Unit: name == unit}
		for _, h := range all {
			if err := use.add(h, steps); err != nil {
				return err
			}
		}
		if len(use.Roles) > 0 || use.Count > 0 || use.Unit {
			return use
		}
		row, err = oneModelRow(tx.QueryRow(ctx, "UPDATE model_rows SET removed_by = $2, removed_at = clock_timestamp()"+
			" WHERE name = $1 AND removed_at IS NULL RETURNING runtime, name, nickname, origin, trains", name, accountID))
		if errors.Is(err, ErrUnknown) { // removed before: said with the row that ended last
			row, err = oneModelRow(tx.QueryRow(ctx, "SELECT runtime, name, nickname, origin, trains FROM model_rows"+
				" WHERE name = $1 AND removed_at IS NOT NULL ORDER BY removed_at DESC LIMIT 1", name))
			if err == nil {
				return ErrRemovedBefore
			}
		}
		return err
	})
	if errors.Is(err, ErrRemovedBefore) {
		return row, err
	}
	if err != nil {
		return ModelRow{}, err
	}
	return row, nil
}

// Rename gives the live row of a name another nickname and returns the row as it is then; ErrUnknown when there
// is none.
func (w *ModelListWriter) Rename(ctx context.Context, name, nickname string) (ModelRow, error) {
	return oneModelRow(w.pool.QueryRow(ctx, "UPDATE model_rows SET nickname = $2 WHERE name = $1 AND removed_at IS NULL"+
		" RETURNING runtime, name, nickname, origin, trains", name, nickname))
}

func oneModelRow(r pgx.Row) (ModelRow, error) {
	var m ModelRow
	switch err := r.Scan(&m.Runtime, &m.Name, &m.Nickname, &m.Origin, &m.Trains); {
	case errors.Is(err, pgx.ErrNoRows):
		return ModelRow{}, ErrUnknown
	case err != nil:
		return ModelRow{}, fmt.Errorf("change the list of models: %w", err)
	}
	return m, nil
}
