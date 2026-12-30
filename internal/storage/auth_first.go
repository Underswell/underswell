package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// FirstAccountID reads the first account's ID; found is false while there is none. An error is never "none".
func (s *AuthStore) FirstAccountID(ctx context.Context) (id string, found bool, err error) {
	err = s.pool.QueryRow(ctx, "SELECT id::text FROM accounts WHERE is_first").Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read the first account: %w", err)
	}
	return id, true, nil
}
