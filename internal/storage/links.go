package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// NewLink is a link to store.
type NewLink = authstate.NewLink

// MakeLink stores a link with its line of who did what (users design v3, sections 4A and 4E). The database gives it
// its life and what it was made from. It ends the former password link of the account, and the invitations of that
// name or address that are past their life; an open invitation is ended only by naming it in Replaces.
func (s *AuthStore) MakeLink(ctx context.Context, n NewLink) error {
	ids := []string{n.ActorID}
	if n.Purpose == "password" {
		ids = append(ids, n.AccountID)
	}
	err := s.withAccounts(ctx, ids, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, n.ActorID) {
			return ErrAccountChanged
		}
		if err := sessionLive(ctx, tx, n.Session, n.ActorID); err != nil {
			return err
		}
		if n.Purpose == "password" {
			return passwordLink(ctx, tx, rows, n)
		}
		return inviteLink(ctx, tx, n)
	})
	switch _, constraint := pgErrorCode(err); {
	case constraint == "account_links_one_invited_name":
		return ErrNameTaken
	case constraint == "account_links_one_invited_address":
		return ErrAddressTaken
	case err != nil:
		return fmt.Errorf("make a link: %w", err)
	}
	return nil
}

func passwordLink(ctx context.Context, tx pgx.Tx, rows map[string]personRow, n NewLink) error {
	// with her session alone her password would change without being asked: she has ChangePassword
	var oneself bool
	if err := tx.QueryRow(ctx, `SELECT $1::uuid = $2::uuid`, n.ActorID, n.AccountID).Scan(&oneself); err != nil {
		return err
	}
	if oneself {
		return ErrOneself
	}
	if !present(rows, n.AccountID) {
		return ErrNoAccount
	}
	if rows[n.AccountID].first {
		return ErrFirstAccountLink
	}
	if _, err := tx.Exec(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
		WHERE account_id = $1 AND purpose = 'password' AND used_at IS NULL AND voided_at IS NULL`, n.AccountID); err != nil {
		return err
	}
	return storeLink(ctx, tx, n, did.LinkMade, did.Result{Outcome: did.Done, SubjectID: n.AccountID})
}

func inviteLink(ctx context.Context, tx pgx.Tx, n NewLink) error {
	act := did.Invited
	if n.Replaces != "" {
		var err error
		if n.Username, n.Email, err = endInvitation(ctx, tx, n.Replaces); err != nil {
			return err
		}
		act = did.InvitationReplaced
	}
	if _, err := tx.Exec(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
		WHERE purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL AND expires_at <= clock_timestamp()
		  AND (username = $1 OR lower(email) = lower($2))`, n.Username, n.Email); err != nil {
		return err
	}
	if err := storeLink(ctx, tx, n, act, did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.InviteThing, ID: n.ID, Name: n.Username}}); err != nil {
		return err
	}
	// asked after the insert: it waited for an entry by the former invitation, whose account is seen only now
	var name, address bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE username = $1),
		EXISTS (SELECT 1 FROM accounts WHERE lower(email) = lower($2) AND removed_at IS NULL)`, n.Username, n.Email).
		Scan(&name, &address); err != nil {
		return err
	}
	if name {
		return ErrNameTaken
	}
	if address {
		return ErrAddressTaken
	}
	return nil
}

// endInvitation voids an open invitation and gives whom it invited, or ErrNoLink.
func endInvitation(ctx context.Context, tx pgx.Tx, id string) (name, email string, err error) {
	err = tx.QueryRow(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
		WHERE id = $1 AND purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL RETURNING username, coalesce(email, '')`, id).
		Scan(&name, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoLink
	}
	return name, email, err
}

// storeLink writes the act, the link that names it and the result.
func storeLink(ctx context.Context, tx pgx.Tx, n NewLink, act did.Act, result did.Result) error {
	actID, err := InsertAct(ctx, tx, Act{ActorID: n.ActorID, Via: n.Via, Act: string(act)})
	if err != nil {
		return err
	}
	state := ""
	if n.Mail && n.Email != "" {
		state = "waiting"
		if n.To != nil {
			*n.To = n.Email
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_links (id, purpose, account_id, username, email, key_digest, act_id, mail_state)
		VALUES ($1, $2, NULLIF($3, '')::uuid, NULLIF($4, ''), NULLIF($5, ''), $6, $7, NULLIF($8, ''))`,
		n.ID, n.Purpose, n.AccountID, n.Username, n.Email, n.KeyDigest, actID, state); err != nil {
		return err
	}
	return InsertActEnd(ctx, tx, ActEnd{ActID: actID, Step: did.Work, Result: result})
}

// CancelInvitation ends an open invitation, with its line, or is ErrNoLink.
func (s *AuthStore) CancelInvitation(ctx context.Context, actorID, via string, session []byte, id string) error {
	err := s.withAccounts(ctx, []string{actorID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		if err := sessionLive(ctx, tx, session, actorID); err != nil {
			return err
		}
		name, _, err := endInvitation(ctx, tx, id)
		if err != nil {
			return err
		}
		actID, err := InsertAct(ctx, tx, Act{ActorID: actorID, Via: via, Act: string(did.InvitationCancelled)})
		if err != nil {
			return err
		}
		return InsertActEnd(ctx, tx, ActEnd{ActID: actID, Step: did.Work,
			Result: did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.InviteThing, ID: id, Name: name}}})
	})
	if err != nil {
		return fmt.Errorf("cancel an invitation: %w", err)
	}
	return nil
}

// LinkState reads the state of the link of a key by its digest. It only reads. An open link must still be bound to the
// account as it is (rule 1), whatever the triggers ended; a used one is told until the end of its life.
func (s *AuthStore) LinkState(ctx context.Context, keyDigest []byte) (authstate.LinkState, error) {
	var r authstate.LinkState
	ctx, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	err := s.pool.QueryRow(ctx, `
		SELECT CASE WHEN l.used_at IS NULL THEN 'open' ELSE 'used' END, l.purpose, coalesce(a.username, l.username),
		       CASE WHEN l.purpose = 'invite' AND l.used_at IS NULL THEN coalesce(m.username, '') ELSE '' END
		  FROM account_links l LEFT JOIN accounts a ON a.id = l.account_id LEFT JOIN accounts m ON m.id = l.made_by
		 WHERE l.key_digest = $1 AND l.voided_at IS NULL AND l.expires_at > clock_timestamp() AND a.removed_at IS NULL
		   AND (l.used_at IS NOT NULL OR l.account_id IS NULL
		        OR a.credential_version = l.for_version AND a.email IS NOT DISTINCT FROM l.for_email)`, keyDigest).
		Scan(&r.State, &r.Purpose, &r.Username, &r.InvitedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return authstate.LinkState{State: "gone"}, nil
	}
	if err != nil {
		return authstate.LinkState{}, fmt.Errorf("read the state of a link: %w", err)
	}
	return r, nil
}

// EnterByInvitation uses an open invitation and makes its account, with the line: all or nothing. The link's one
// UPDATE is the lock (section 4E): of two uses, and of a use against a cancel or its maker's removal, the second finds
// nothing, ErrNoLink. A name that is taken leaves the link open, ErrNameTaken.
func (s *AuthStore) EnterByInvitation(ctx context.Context, keyDigest []byte, i authstate.Invitee) (authstate.Joined, error) {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	var joined authstate.Joined
	use := func(tx pgx.Tx) error {
		var email string
		err := tx.QueryRow(ctx, `UPDATE account_links SET used_at = clock_timestamp()
			WHERE key_digest = $1 AND purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL AND expires_at > clock_timestamp()
			RETURNING username, coalesce(email, '')`, keyDigest).Scan(&joined.Username, &email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoLink
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO accounts (id, username, password_hash, totp_sealed, is_first, totp_enabled, email)
			VALUES ($1, $2, $3, $4, false, false, CASE WHEN NOT EXISTS
				(SELECT 1 FROM accounts WHERE lower(email) = lower($5) AND removed_at IS NULL) THEN NULLIF($5, '') END)
			RETURNING $5 <> '' AND email IS NULL`, i.ID, joined.Username, i.PasswordHash, i.TOTPSealed, email).Scan(&joined.AddressTaken); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{Via: "link", Act: string(did.EnteredByInvitation)}, i.ID)
	}
	err := pgx.BeginFunc(ctx, s.pool, use)
	if _, constraint := pgErrorCode(err); constraint == "accounts_one_address" {
		err = pgx.BeginFunc(ctx, s.pool, use) // somebody took the address at this instant: now it is seen
	}
	if _, constraint := pgErrorCode(err); constraint == "accounts_username_key" {
		return authstate.Joined{}, ErrNameTaken
	}
	if err != nil {
		return authstate.Joined{}, fmt.Errorf("enter by an invitation: %w", err)
	}
	return joined, nil
}
