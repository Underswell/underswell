package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ModelRow is one live row of the person's list of models (migration 038).
type ModelRow struct{ Runtime, Name, Nickname, Origin, Trains string }

// ModelRows reads the live rows: by provider, and in each in the list's order.
func (r *SettledReader) ModelRows(ctx context.Context) ([]ModelRow, error) {
	return r.modelRows(ctx, "")
}

// ChoosableModels is the rows of ModelRows that a new choice may name (model_can_be_chosen).
func (r *SettledReader) ChoosableModels(ctx context.Context) ([]ModelRow, error) {
	return r.modelRows(ctx, " AND model_can_be_chosen(runtime, name)")
}

func (r *SettledReader) modelRows(ctx context.Context, and string) ([]ModelRow, error) {
	rows, err := r.pool.Query(ctx, "SELECT runtime, name, nickname, origin, trains FROM model_rows WHERE removed_at IS NULL"+and+" ORDER BY runtime, place, id")
	if err != nil {
		return nil, fmt.Errorf("read the list of models: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ModelRow])
	if err != nil {
		return nil, fmt.Errorf("read the list of models: %w", err)
	}
	return list, nil
}
