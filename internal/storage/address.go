package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// ChangeAddress is the person's own change of her address (users design v3, sections 2 and 4E), of the account as her
// password found it (ErrAccountChanged) and with a live session of hers, which stays. With no link to store the
// address counts at once, not confirmed. With one, nothing of the account changes: the link waits to be mailed to the
// new address, and it ends the former one. An address of somebody else is ErrAddressTaken.
func (s *AuthStore) ChangeAddress(ctx context.Context, c authstate.AddressChange) error {
	err := s.withAccounts(ctx, []string{c.AccountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !asRead(rows, c.AccountID, c.Version) {
			return ErrAccountChanged
		}
		if err := sessionLive(ctx, tx, c.Session, c.AccountID); err != nil {
			return err
		}
		// what was decided on mail set or not still holds: under the settings row, or with no row under its lock
		if err := mailSettingsLock(ctx, tx, true); err != nil {
			return err
		}
		set, err := readMail(ctx, tx, " FOR SHARE")
		if err != nil {
			return err
		}
		if (set.Kind != "") != (c.LinkID != "") {
			return ErrMailChanged
		}
		var taken, same bool
		if err := tx.QueryRow(ctx, `SELECT
			EXISTS (SELECT 1 FROM accounts WHERE lower(email) = lower($2) AND removed_at IS NULL AND id <> $1),
			email IS NOT DISTINCT FROM $2 FROM accounts WHERE id = $1`, c.AccountID, c.Email).Scan(&taken, &same); err != nil {
			return err
		}
		if taken {
			return ErrAddressTaken
		}
		asked := Act{ActorID: c.AccountID, Via: "session", Act: string(did.AddressAsked)}
		if c.LinkID == "" {
			if same {
				return nil
			}
			if _, err := tx.Exec(ctx, `UPDATE accounts SET email = $2 WHERE id = $1`, c.AccountID, c.Email); err != nil {
				return err
			}
			return insertDone(ctx, tx, asked, c.AccountID)
		}
		return addressLink(ctx, tx, asked, c.AccountID, c.Email, c.LinkID, c.KeyDigest)
	})
	if _, constraint := pgErrorCode(err); constraint == "accounts_one_address" {
		return ErrAddressTaken // somebody took it at this instant
	}
	if err != nil {
		return fmt.Errorf("change an address: %w", err)
	}
	return nil
}

// addressLink writes the act and the link that will confirm email, waiting to be mailed there.
func addressLink(ctx context.Context, tx pgx.Tx, a Act, accountID, email, linkID string, keyDigest []byte) error {
	if _, err := tx.Exec(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
		WHERE account_id = $1 AND purpose = 'email' AND used_at IS NULL AND voided_at IS NULL`, accountID); err != nil {
		return err
	}
	act, err := InsertAct(ctx, tx, a)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_links (id, purpose, account_id, email, key_digest, act_id, mail_state)
		VALUES ($1, 'email', $2, $3, $4, $5, 'waiting')`, linkID, accountID, email, keyDigest, act); err != nil {
		return err
	}
	return InsertActEnd(ctx, tx, ActEnd{ActID: act, Step: did.Work, Result: did.Result{Outcome: did.Done, SubjectID: accountID}})
}

// OwnProfile is the person herself with the address that waits to be confirmed and how its mail stands, both empty
// when none does: one statement, so that they are of one instant.
func (s *AuthStore) OwnProfile(ctx context.Context, accountID string) (p authstate.OwnProfile, err error) {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	err = s.pool.QueryRow(ctx, `SELECT a.id::text, a.username, coalesce(a.email, ''), a.email_verified_at IS NOT NULL,
		a.is_first, a.created_at, coalesce(l.email, ''), CASE
		WHEN l.mail_state = 'waiting' AND l.made_at <= statement_timestamp() - interval '6 minutes' THEN 'unknown'
		ELSE coalesce(l.mail_state, '') END
		FROM accounts a LEFT JOIN account_links l ON l.account_id = a.id AND l.purpose = 'email'
		  AND l.used_at IS NULL AND l.voided_at IS NULL AND l.expires_at > statement_timestamp()
		  AND a.credential_version = l.for_version AND a.email IS NOT DISTINCT FROM l.for_email
		WHERE a.id = $1 AND a.removed_at IS NULL`, accountID).
		Scan(&p.ID, &p.Username, &p.Email, &p.Confirmed, &p.First, &p.Since, &p.Pending, &p.PendingMail)
	if errors.Is(err, pgx.ErrNoRows) {
		return authstate.OwnProfile{}, authstate.ErrNoAccount
	}
	if err != nil {
		return authstate.OwnProfile{}, fmt.Errorf("read the profile: %w", err)
	}
	return p, nil
}

// ConfirmAddress uses an open address link: the address counts and is confirmed, with the line, all or nothing. No
// session or token ends. An address that is somebody else's by then is ErrAddressTaken and leaves the link open.
// former is the confirmed address it replaced, to be told; else empty.
func (s *AuthStore) ConfirmAddress(ctx context.Context, keyDigest []byte) (username, former string, err error) {
	look, cancel := BeginActWithin(ctx)
	defer cancel()
	var account string
	err = s.pool.QueryRow(look, `SELECT account_id::text FROM account_links WHERE key_digest = $1 AND purpose = 'email'`,
		keyDigest).Scan(&account)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNoLink
	}
	if err != nil {
		return "", "", fmt.Errorf("confirm an address: %w", err)
	}
	err = s.withAccounts(ctx, []string{account}, func(ctx context.Context, tx pgx.Tx, _ map[string]personRow) error {
		var email string
		// the link is marked used before the account changes: the change voids the open ones
		err := tx.QueryRow(ctx, `UPDATE account_links l SET used_at = clock_timestamp() FROM accounts a
			WHERE l.key_digest = $1 AND l.purpose = 'email' AND l.used_at IS NULL AND l.voided_at IS NULL
			  AND l.expires_at > clock_timestamp() AND a.id = l.account_id AND a.removed_at IS NULL
			  AND a.credential_version = l.for_version AND a.email IS NOT DISTINCT FROM l.for_email
			RETURNING l.email, a.username, CASE WHEN a.email_verified_at IS NOT NULL AND lower(a.email) <> lower(l.email)
				THEN a.email ELSE '' END`, keyDigest).Scan(&email, &username, &former)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoLink
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET email = $2, email_verified_at = clock_timestamp() WHERE id = $1`,
			account, email); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{Via: "link", Act: string(did.AddressConfirmed)}, account)
	})
	if _, constraint := pgErrorCode(err); constraint == "accounts_one_address" {
		return "", "", ErrAddressTaken
	}
	if err != nil {
		return "", "", fmt.Errorf("confirm an address: %w", err)
	}
	return username, former, nil
}

// AskConfirmationAtEntry stores the link that confirms the address of a person who has just entered, waiting to be
// mailed, and gives the address; empty when she has none to confirm.
func (s *AuthStore) AskConfirmationAtEntry(ctx context.Context, accountID, linkID string, keyDigest []byte) (email string, err error) {
	err = s.withAccounts(ctx, []string{accountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, accountID) {
			return nil
		}
		set, err := readMail(ctx, tx, " FOR SHARE")
		if err != nil || set.Kind == "" {
			return err
		}
		// an open address link holds it back: she may have asked for another address since she entered
		err = tx.QueryRow(ctx, `SELECT email FROM accounts a WHERE id = $1 AND email IS NOT NULL AND email_verified_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM account_links l WHERE l.account_id = a.id AND l.purpose = 'email'
			  AND l.used_at IS NULL AND l.voided_at IS NULL AND l.expires_at > clock_timestamp()
			  AND l.for_version = a.credential_version AND l.for_email IS NOT DISTINCT FROM a.email)`,
			accountID).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// an earlier rule took addresses that cannot be mailed: she can correct it in her profile
		if !authstate.MailAddress(email) {
			email = ""
			return nil
		}
		return addressLink(ctx, tx, Act{Via: "link", Act: string(did.AddressAsked)}, accountID, email, linkID, keyDigest)
	})
	if err != nil {
		return "", fmt.Errorf("ask a confirmation at the entry: %w", err)
	}
	return email, nil
}
