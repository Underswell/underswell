package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// PasswordByLink uses an open password link and stores the new password, ending every session and token of the
// account, with the line: all or nothing. The link's one UPDATE, under the account's lock, asks that the account is
// still as the link found it (users design v3, rule 1 and section 4E); else ErrNoLink. It gives the account as it is
// after the change.
func (s *AuthStore) PasswordByLink(ctx context.Context, keyDigest []byte, passwordHash string) (authstate.Account, error) {
	a := authstate.Account{}
	var maker *string
	look, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	err := s.pool.QueryRow(look, `SELECT account_id::text, made_by::text FROM account_links WHERE key_digest = $1 AND account_id IS NOT NULL`,
		keyDigest).Scan(&a.ID, &maker)
	if errors.Is(err, pgx.ErrNoRows) {
		return authstate.Account{}, ErrNoLink
	}
	if err != nil {
		return authstate.Account{}, fmt.Errorf("set a password by a link: %w", err)
	}
	// the maker too: the new password voids the links she made, among them one her subject may be using against her
	ids := []string{a.ID}
	if maker != nil {
		ids = append(ids, *maker)
	}
	err = s.withAccounts(ctx, ids, func(ctx context.Context, tx pgx.Tx, _ map[string]personRow) error {
		// the link is marked used before the account changes: the change voids the open ones
		tag, err := tx.Exec(ctx, `UPDATE account_links l SET used_at = clock_timestamp() FROM accounts a
			WHERE l.key_digest = $1 AND l.purpose = 'password' AND l.used_at IS NULL AND l.voided_at IS NULL
			  AND l.expires_at > clock_timestamp() AND a.id = l.account_id AND a.removed_at IS NULL
			  AND a.credential_version = l.for_version AND a.email IS NOT DISTINCT FROM l.for_email`, keyDigest)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNoLink
		}
		if err := tx.QueryRow(ctx, `UPDATE accounts SET password_hash = $2, password_set_at = clock_timestamp() WHERE id = $1
			RETURNING username, credential_version, NOT totp_enabled`, a.ID, passwordHash).Scan(&a.Username, &a.CredentialVersion, &a.TOTPOff); err != nil {
			return err
		}
		if err := endSessions(ctx, tx, a.ID, nil); err != nil {
			return err
		}
		if err := endTokens(ctx, tx, a.ID); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{Via: "link", Act: string(did.PasswordByLink)}, a.ID)
	})
	if err != nil {
		return authstate.Account{}, fmt.Errorf("set a password by a link: %w", err)
	}
	return a, nil
}

// endSessions ends every session of the account but the one of keep, which may be nil.
func endSessions(ctx context.Context, tx pgx.Tx, accountID string, keep []byte) error {
	_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = clock_timestamp()
		WHERE account_id = $1 AND revoked_at IS NULL AND token_digest IS DISTINCT FROM $2`, accountID, keep)
	return err
}

// ChangePassword stores the person's own new password, with the line. It is of the account as her current password
// found it (ErrAccountChanged) and asked with a session of hers that is live (ErrNoSession), which stays; her other
// sessions end. It gives how many of her tokens live: they are kept.
func (s *AuthStore) ChangePassword(ctx context.Context, accountID string, version int, session []byte, passwordHash string) (tokens int, err error) {
	err = s.withAccounts(ctx, []string{accountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !asRead(rows, accountID, version) {
			return ErrAccountChanged
		}
		if err := sessionLive(ctx, tx, session, accountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2, password_set_at = clock_timestamp() WHERE id = $1`,
			accountID, passwordHash); err != nil {
			return err
		}
		if err := endSessions(ctx, tx, accountID, session); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM bearer_tokens WHERE account_id = $1 AND revoked_at IS NULL
			AND expires_at > clock_timestamp()`, accountID).Scan(&tokens); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{ActorID: accountID, Via: "session", Act: string(did.PasswordChanged)}, accountID)
	})
	if err != nil {
		return 0, fmt.Errorf("change a password: %w", err)
	}
	return tokens, nil
}

// RemoveAccount removes a person, ends her sessions and tokens and writes the line; the database ends the open links
// for her and made by her. Both rows are locked in the order of their ids, so of two who remove each other the second
// finds that she is removed. The actor must be there (ErrAccountChanged); the other not oneself (ErrOneself), there
// (ErrNoAccount) and not the first (ErrFirstAccountStays).
func (s *AuthStore) RemoveAccount(ctx context.Context, actorID string, session []byte, accountID string) error {
	err := s.withAccounts(ctx, []string{actorID, accountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		if err := sessionLive(ctx, tx, session, actorID); err != nil {
			return err
		}
		// asked of the database: one account can be written in more than one way
		var oneself bool
		if err := tx.QueryRow(ctx, `SELECT $1::uuid = $2::uuid`, actorID, accountID).Scan(&oneself); err != nil {
			return err
		}
		if oneself {
			return ErrOneself
		}
		if !present(rows, accountID) {
			return ErrNoAccount
		}
		if rows[accountID].first {
			return ErrFirstAccountStays
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET removed_at = clock_timestamp(), removed_by = $2 WHERE id = $1`,
			accountID, actorID); err != nil {
			return err
		}
		if err := endSessions(ctx, tx, accountID, nil); err != nil {
			return err
		}
		if err := endTokens(ctx, tx, accountID); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{ActorID: actorID, Via: "session", Act: string(did.Removed)}, accountID)
	})
	if err != nil {
		return fmt.Errorf("remove a person: %w", err)
	}
	return nil
}

// endTokens ends every token of the account.
func endTokens(ctx context.Context, tx pgx.Tx, accountID string) error {
	_, err := tx.Exec(ctx, `UPDATE bearer_tokens SET revoked_at = clock_timestamp() WHERE account_id = $1 AND revoked_at IS NULL`, accountID)
	return err
}

// LastSeen says by account id when each person who is not removed last used the console in a browser: the latest
// activity of any session of hers, ended ones too. A token is not a use. Who never signed in is not in the map.
func (s *AuthStore) LastSeen(ctx context.Context) (map[string]time.Time, error) {
	return lastSeen(ctx, s.pool)
}

func lastSeen(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) (map[string]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT s.account_id::text, max(s.last_activity_at) FROM sessions s
		JOIN accounts a ON a.id = s.account_id WHERE a.removed_at IS NULL GROUP BY s.account_id`)
	if err != nil {
		return nil, fmt.Errorf("read when people were last seen: %w", err)
	}
	seen := map[string]time.Time{}
	var id string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error { seen[id] = at; return nil }); err != nil {
		return nil, fmt.Errorf("read when people were last seen: %w", err)
	}
	return seen, nil
}
