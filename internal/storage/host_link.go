package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// HostPasswordLink stores the password link that the machine's command asked for the account of that name, under its
// lock, and ends the former one; the first account's too. actID is the command's line of who did what, written before
// its work: the database copies from it that nobody signed in made the link. It gives the account, ErrNoAccount for a
// name that nobody has or whose account was removed.
func (s *AuthStore) HostPasswordLink(ctx context.Context, actID int64, n NewLink) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM accounts WHERE username = $1 AND removed_at IS NULL`, n.Username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoAccount
	}
	if err != nil {
		return "", fmt.Errorf("make a link: %w", err)
	}
	err = s.withAccounts(ctx, []string{id}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, id) {
			return ErrNoAccount
		}
		if _, err := tx.Exec(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
			WHERE account_id = $1 AND purpose = 'password' AND used_at IS NULL AND voided_at IS NULL`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_links (id, purpose, account_id, key_digest, act_id)
			VALUES ($1, 'password', $2, $3, $4)`, n.ID, id, n.KeyDigest, actID)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("make a link: %w", err)
	}
	return id, nil
}
