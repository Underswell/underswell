package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// TaskInput reads a stored task's immutable product input, nil when it has none: what the recovery
// at start selects the task's product from. An unknown id, a malformed one included, is
// ErrTaskNotFound.
func (r *SettledReader) TaskInput(ctx context.Context, taskID string) ([]byte, error) {
	var input []byte
	err := r.pool.QueryRow(ctx, `SELECT product_input FROM tasks WHERE id::text = $1`, taskID).Scan(&input)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read the task's input: %w", err)
	}
	return input, nil
}
