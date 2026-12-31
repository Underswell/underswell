package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/did"
)

// The limits of "I forgot" (users design v3, section 2): one for an account in 5 minutes, 20 an hour for the
// installation. The desk of the mail asks one at a time.
const (
	forgotApart  = "5 minutes"
	forgotHourly = 20
)

// ForgotPassword makes the password link of the account of that name, waiting to be mailed, and gives the address it
// goes to. It does nothing, ok false, unless mail is saved and the account is present with a confirmed address, or
// when a limit is reached: then the former link stays as it is.
func (s *AuthStore) ForgotPassword(ctx context.Context, username, linkID string, keyDigest []byte) (to string, ok bool, err error) {
	look, cancel := BeginActWithin(ctx)
	defer cancel()
	var account string
	err = s.pool.QueryRow(look, `SELECT id::text FROM accounts WHERE username = $1 AND removed_at IS NULL
		AND email_verified_at IS NOT NULL AND EXISTS (SELECT 1 FROM mail_settings WHERE kind IS NOT NULL)`, username).Scan(&account)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("make a forgotten password's link: %w", err)
	}
	err = s.withAccounts(ctx, []string{account}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, account) {
			return nil
		}
		// mail removed since the look: the former link stays and nothing is counted
		set, err := readMail(ctx, tx, " FOR SHARE")
		if err != nil || set.Kind == "" {
			return err
		}
		var address string
		var recent bool
		var hour int
		err = tx.QueryRow(ctx, `SELECT email,
			EXISTS (SELECT 1 FROM account_links WHERE account_id = a.id AND purpose = 'password' AND made_via = 'open'
				AND made_at > clock_timestamp() - $2::interval),
			(SELECT count(*) FROM account_links WHERE made_via = 'open' AND made_at > clock_timestamp() - interval '1 hour')
			FROM accounts a WHERE id = $1 AND email_verified_at IS NOT NULL`, account, forgotApart).Scan(&address, &recent, &hour)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && (recent || hour >= forgotHourly) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE account_links SET voided_at = clock_timestamp()
			WHERE account_id = $1 AND purpose = 'password' AND used_at IS NULL AND voided_at IS NULL`, account); err != nil {
			return err
		}
		act, err := InsertAct(ctx, tx, Act{Via: "open", Act: string(did.ForgotPassword)})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO account_links (id, purpose, account_id, key_digest, act_id, mail_state)
			VALUES ($1, 'password', $2, $3, $4, 'waiting')`, linkID, account, keyDigest, act); err != nil {
			return err
		}
		if err := InsertActEnd(ctx, tx, ActEnd{ActID: act, Step: did.Work, Result: did.Result{Outcome: did.Done, SubjectID: account}}); err != nil {
			return err
		}
		to, ok = address, true
		return nil
	})
	if err != nil {
		return "", false, fmt.Errorf("make a forgotten password's link: %w", err)
	}
	return to, ok, nil
}
