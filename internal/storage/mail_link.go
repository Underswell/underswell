package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/did"
)

// ClaimLinkMail takes the waiting mail of a link to be sent, once: false when it was claimed or ended before, or
// the link is not open and bound to the account as it is (rule 1 of section 2).
// The settings row is held, so that a save or a removal comes wholly before the claim, which then says
// ErrMailChanged, or wholly after it, when the mail is already on its way.
func (s *AuthStore) ClaimLinkMail(ctx context.Context, linkID string, revision int) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, mailWait)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("claim the mail of a link: %w", err)
	}
	defer rollbackMail(ctx, tx)
	set, err := readMail(ctx, tx, " FOR SHARE")
	if err != nil {
		return false, err
	}
	if set.Kind == "" {
		return false, nil
	}
	if set.Revision != revision {
		return false, ErrMailChanged
	}
	tag, err := tx.Exec(ctx, `
		UPDATE account_links SET mail_claimed_at = clock_timestamp()
		 WHERE id = $1 AND mail_state = 'waiting' AND mail_claimed_at IS NULL AND used_at IS NULL AND voided_at IS NULL
		   AND expires_at > clock_timestamp()
		   AND (account_id IS NULL OR EXISTS (SELECT 1 FROM accounts a WHERE a.id = account_links.account_id
		       AND a.removed_at IS NULL AND a.credential_version = account_links.for_version
		       AND a.email IS NOT DISTINCT FROM account_links.for_email))`, linkID)
	if err != nil {
		return false, fmt.Errorf("claim the mail of a link: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("claim the mail of a link: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// SettleAbandonedMail ends every mail that has waited age and more, without sending it: its queue was in memory, or
// the write of its end failed. A claimed one may have gone out (not known); the other did not (not sent).
func (s *AuthStore) SettleAbandonedMail(ctx context.Context, age time.Duration) error {
	rows, err := s.pool.Query(ctx, `SELECT id::text, mail_claimed_at IS NOT NULL FROM account_links
		WHERE mail_state = 'waiting' AND coalesce(mail_claimed_at, made_at) <= clock_timestamp() - make_interval(secs => $1)`, age.Seconds())
	if err != nil {
		return fmt.Errorf("read the lost mails: %w", err)
	}
	type lost struct {
		id      string
		claimed bool
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l lost, err error) {
		return l, row.Scan(&l.id, &l.claimed)
	})
	if err != nil {
		return fmt.Errorf("read the lost mails: %w", err)
	}
	for _, m := range all {
		end, result := "not_sent", did.Result{Outcome: did.Refused, About: "not_sent"}
		if m.claimed {
			end, result = "unknown", did.Result{Outcome: did.Unknown}
		}
		if err := s.settleLinkMail(ctx, m.id, end, result, m.claimed); err != nil {
			return err
		}
	}
	return nil
}

// EndLinkMail writes how a claimed mail ended, on the link and as the result of its act, step mail: both or
// neither. Only a waiting mail ends, so one that has ended already stays as it is.
func (s *AuthStore) EndLinkMail(ctx context.Context, linkID, end string, result did.Result) error {
	return s.settleLinkMail(ctx, linkID, end, result, true)
}

// DropLinkMail writes that the mail of a link was not sent, only while nobody has claimed it.
func (s *AuthStore) DropLinkMail(ctx context.Context, linkID string, result did.Result) error {
	return s.settleLinkMail(ctx, linkID, "not_sent", result, false)
}

func (s *AuthStore) settleLinkMail(ctx context.Context, linkID, end string, result did.Result, claimed bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("end the mail of a link: %w", err)
	}
	defer rollbackMail(ctx, tx)
	var act int64
	err = tx.QueryRow(ctx, `UPDATE account_links SET mail_state = $2 WHERE id = $1 AND mail_state = 'waiting'
		AND (mail_claimed_at IS NOT NULL) = $3 RETURNING act_id`, linkID, end, claimed).Scan(&act)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("end the mail of a link: %w", err)
	}
	// it is about whom the act was about
	err = tx.QueryRow(ctx, `SELECT coalesce(subject_id::text, ''), thing_kind, thing_id, thing FROM act_results
		WHERE act_id = $1 AND step = 'work' ORDER BY id DESC LIMIT 1`, act).
		Scan(&result.SubjectID, &result.Thing.Kind, &result.Thing.ID, &result.Thing.Name)
	if err != nil {
		return fmt.Errorf("read what the act of a link was about: %w", err)
	}
	if err := InsertActEnd(ctx, tx, ActEnd{ActID: act, Step: did.Mail, Result: result}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("end the mail of a link: %w", err)
	}
	return nil
}

// LinkMailState is how the mail of a link stands: empty when none was asked. One that has waited 6 minutes was
// lost by a stop of the program, and nobody knows how it ended.
func (s *AuthStore) LinkMailState(ctx context.Context, linkID string) (string, error) {
	var state string
	err := s.pool.QueryRow(ctx, `SELECT CASE
		WHEN mail_state = 'waiting' AND made_at <= clock_timestamp() - interval '6 minutes' THEN 'unknown'
		ELSE coalesce(mail_state, '') END FROM account_links WHERE id = $1`, linkID).Scan(&state)
	if err != nil {
		return "", fmt.Errorf("read the mail of a link: %w", err)
	}
	return state, nil
}
