package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// mailSettingsLockKey is the advisory key of mailSettingsLock ("uwmail").
const mailSettingsLockKey int64 = 0x75776d61696c

// mailSettingsLock stands for the row of mail_settings while there is none, which a row lock cannot hold: an address
// change takes it shared, the first save of the mail and a first waiting pair exclusive, for the transaction. Its place:
// after the accounts, before the settings are read.
func mailSettingsLock(ctx context.Context, tx pgx.Tx, shared bool) error {
	lock := `SELECT pg_advisory_xact_lock($1)`
	if shared {
		lock = `SELECT pg_advisory_xact_lock_shared($1)`
	}
	_, err := tx.Exec(ctx, lock, mailSettingsLockKey)
	return err
}

// personRow is an account as it is under the lock.
type personRow struct {
	removed, first, totp bool
	version              int
}

// withAccounts is the one locking rule of everything that touches a person's way in (users design v3, section 4E): in
// one transaction it locks the accounts in the order of their ids, reads them as they are now, runs do and commits.
// The order of locks: the accounts, then mailSettingsLock, then the row of mail_settings, then account_links.
// do takes the context it is given: it is bounded, so a write that gets no answer holds nobody. FOR NO KEY UPDATE does not stop the foreign keys of other tables. An id with no row is not in the map.
func (s *AuthStore) withAccounts(ctx context.Context, ids []string, do func(context.Context, pgx.Tx, map[string]personRow) error) error {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// the database gives the order: it reads one id in more than one way of writing it
		asked, err := tx.Query(ctx, `SELECT id FROM unnest($1::text[]) id ORDER BY id::uuid`, ids)
		if err != nil {
			return err
		}
		ordered, err := pgx.CollectRows(asked, pgx.RowTo[string])
		if err != nil {
			return err
		}
		rows := map[string]personRow{}
		for _, id := range ordered {
			var r personRow
			err := tx.QueryRow(ctx,
				`SELECT removed_at IS NOT NULL, is_first, totp_enabled, credential_version FROM accounts WHERE id = $1 FOR NO KEY UPDATE`, id).
				Scan(&r.removed, &r.first, &r.totp, &r.version)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			rows[id] = r
		}
		return do(ctx, tx, rows)
	})
}

// present says that the account is there and not removed.
func present(rows map[string]personRow, id string) bool {
	r, ok := rows[id]
	return ok && !r.removed
}

// asRead says that the account is present and its way in is still the one read with version.
func asRead(rows map[string]personRow, id string, version int) bool {
	return present(rows, id) && rows[id].version == version
}
