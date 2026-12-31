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

// ErrNotOwner: the account named is not the first one, the only one a command of this machine may act as.
var ErrNotOwner = errors.New("the account is not the owner account")

// OwnerAccount is the id of the account named username when it is the first account: what a command of this machine
// acts as. The database lets any live person change the installation's settings; the machine never speaks for another.
func (s *AuthStore) OwnerAccount(ctx context.Context, username string) (string, error) {
	var id string
	var first bool
	ctx, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	err := s.pool.QueryRow(ctx, "SELECT id::text, is_first FROM accounts WHERE username = $1", username).Scan(&id, &first)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", ErrNoAccount
	case err != nil:
		return "", fmt.Errorf("read account: %w", err)
	case !first:
		return "", ErrNotOwner
	}
	return id, nil
}

// FirstAccountName is the first account's name, "" while there is none: the one Bosun listens to.
func (s *AuthStore) FirstAccountName(ctx context.Context) (string, error) {
	var name string
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	err := s.pool.QueryRow(ctx, "SELECT username FROM accounts WHERE is_first").Scan(&name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the first account's name: %w", err)
	}
	return name, nil
}
