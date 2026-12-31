package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
)

// membershipPause lets something happen between the first reading of a list and the others; in the program, nothing.
var membershipPause = func() {}

// snapshot runs do in one read-only transaction that sees one instant, in its own time, the wait for a connection
// included.
func (s *AuthStore) snapshot(ctx context.Context, do func(context.Context, pgx.Tx) error) error {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error { return do(ctx, tx) })
}

// Members reads the people who are not removed, by name, each with when she last used the console.
func (s *AuthStore) Members(ctx context.Context) (members []authstate.Member, err error) {
	err = s.snapshot(ctx, func(ctx context.Context, tx pgx.Tx) error {
		members, err = readMembers(ctx, tx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the people: %w", err)
	}
	return members, nil
}

// Membership reads the people and the invitations that still wait, of one instant: who is entering is in one of the two.
func (s *AuthStore) Membership(ctx context.Context) (members []authstate.Member, waiting []authstate.Invitation, err error) {
	err = s.snapshot(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if members, err = readMembers(ctx, tx); err != nil {
			return err
		}
		waiting, err = readInvitations(ctx, tx)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("read the people: %w", err)
	}
	return members, waiting, nil
}

func readMembers(ctx context.Context, tx pgx.Tx) ([]authstate.Member, error) {
	rows, err := tx.Query(ctx, `SELECT id::text, username, coalesce(email, ''), email_verified_at IS NOT NULL, is_first, created_at
		FROM accounts WHERE removed_at IS NULL ORDER BY username`)
	if err != nil {
		return nil, err
	}
	members, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m authstate.Member, err error) {
		err = row.Scan(&m.ID, &m.Username, &m.Email, &m.Confirmed, &m.First, &m.Since)
		return m, err
	})
	if err != nil {
		return nil, err
	}
	membershipPause()
	seen, err := lastSeen(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range members {
		members[i].LastSeen = seen[members[i].ID]
	}
	return members, nil
}

// readInvitations reads the invitations that still wait, those past their life too: they can be replaced or cancelled.
func readInvitations(ctx context.Context, tx pgx.Tx) ([]authstate.Invitation, error) {
	rows, err := tx.Query(ctx, `SELECT id::text, username, coalesce(email, ''), expires_at,
		CASE WHEN mail_state = 'waiting' AND made_at <= clock_timestamp() - interval '6 minutes' THEN 'unknown'
			ELSE coalesce(mail_state, '') END FROM account_links
		WHERE purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL ORDER BY username`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (i authstate.Invitation, err error) {
		err = row.Scan(&i.ID, &i.Username, &i.Email, &i.Expires, &i.Mail)
		return i, err
	})
}
