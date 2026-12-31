package authcmd

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/storage"
)

// accountStore is what the exclusions commands need of the uw_auth database: the id of the first account, the owner, named by its
// username; an account that is not the first is refused with storage.ErrNotOwner, one that does not exist with storage.ErrNoAccount.
type accountStore interface {
	OwnerAccount(ctx context.Context, username string) (string, error)
}

// authOwners answers accountStore on a pool connected as uw_auth.
type authOwners struct{ pool *pgxpool.Pool }

// hostRecorder is an account store that can write the command's line: the real one.
type hostRecorder interface{ Acts() *storage.ActWriter }

var _ hostRecorder = authOwners{}

// Acts is the writer of the line of "who did what" on the same pool.
func (a authOwners) Acts() *storage.ActWriter { return storage.NewActWriter(a.pool) }

// OwnerAccount is storage.AuthStore's, over this pool.
func (a authOwners) OwnerAccount(ctx context.Context, username string) (string, error) {
	return storage.NewAuthStore(a.pool).OwnerAccount(ctx, username)
}
