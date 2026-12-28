package authcmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/exclusions"
	"underswell/internal/storage"
)

// accountStore is what the exclusions commands need of the uw_auth database: the id of the first account, the owner, named by its
// username; an account that is not the first is refused with exclusions.ErrNotOwner, one that does not exist with storage.ErrNoAccount.
type accountStore interface {
	OwnerAccount(ctx context.Context, username string) (string, error)
}

// authOwners answers accountStore on a pool connected as uw_auth.
type authOwners struct{ pool *pgxpool.Pool }

// OwnerAccount is the id of the account named username when it is the first account.
func (a authOwners) OwnerAccount(ctx context.Context, username string) (string, error) {
	var id string
	var first bool
	err := a.pool.QueryRow(ctx, "SELECT id::text, is_first FROM accounts WHERE username = $1", username).Scan(&id, &first)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", storage.ErrNoAccount
	case err != nil:
		return "", fmt.Errorf("read account: %w", err)
	case !first:
		return "", exclusions.ErrNotOwner
	}
	return id, nil
}
