package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// AuthStore is what the auth component does with its database login, uw_auth, on the tables of
// migration 002. Every invariant that must hold under concurrency is one statement here or a
// constraint of the schema, but what touches a person's way in, which goes through withAccounts and
// its row locks (users design v3, section 4E).
type AuthStore struct {
	pool      *pgxpool.Pool
	histories chan struct{} // the turns of the readings of who did what
}

// NewAuthStore wraps a pool connected as uw_auth.
func NewAuthStore(pool *pgxpool.Pool) *AuthStore {
	return &AuthStore{pool: pool, histories: make(chan struct{}, historyAtOnce)}
}

// These aliases preserve the adapter API; the values belong to the auth contract.
var (
	ErrNoAccount          = authstate.ErrNoAccount
	ErrFirstAccountExists = authstate.ErrFirstAccountExists
	ErrNoSession          = authstate.ErrNoSession
	ErrNoBearer           = authstate.ErrNoBearer
	ErrBearerTTL          = authstate.ErrBearerTTL
	ErrAccountChanged     = authstate.ErrAccountChanged
	ErrNameTaken          = authstate.ErrNameTaken
	ErrAddressTaken       = authstate.ErrAddressTaken
	ErrNoLink             = authstate.ErrNoLink
	ErrFirstAccountLink   = authstate.ErrFirstAccountLink
	ErrOneself            = authstate.ErrOneself
	ErrFirstAccountStays  = authstate.ErrFirstAccountStays
)

// The sign-in limits: 5 attempts per account name and 30 per source in a 5-minute window.
const (
	SignInLimit       = authstate.SignInLimit
	SourceSignInLimit = authstate.SourceSignInLimit
	signInWindow      = "5 minutes"
)

// NewAccount is the first account (the only way an account is created in C5).
type NewAccount = authstate.NewAccount

// Account is an account as stored.
type Account = authstate.Account

// CreateFirstAccount inserts the one first account. The unique index accounts_one_first refuses any
// second one, also when two run at once.
func (s *AuthStore) CreateFirstAccount(ctx context.Context, a NewAccount) error {
	ctx, cancel := BeginActWithin(ctx)
	defer cancel()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO accounts (id, username, password_hash, totp_sealed, is_first, totp_enabled) VALUES ($1, $2, $3, $4, true, $5)`,
			a.ID, a.Username, a.PasswordHash, a.TOTPSealed, !a.TOTPOff); err != nil {
			return err
		}
		if !a.OnPage {
			return nil
		}
		return insertDone(ctx, tx, Act{Via: "open", Act: string(did.FirstAccountMade)}, a.ID)
	})
	// only the account's own two constraints say that it exists; a violation of the line's is a failure
	if code, constraint := pgErrorCode(err); code == "23505" && (constraint == "accounts_one_first" || constraint == "accounts_username_key") {
		return ErrFirstAccountExists
	}
	if err != nil {
		return fmt.Errorf("create the first account: %w", err)
	}
	return nil
}

// AccountsExist reports whether any account exists. An error is never "no account".
func (s *AuthStore) AccountsExist(ctx context.Context) (bool, error) {
	var exist bool
	if err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts)").Scan(&exist); err != nil {
		return false, fmt.Errorf("read whether an account exists: %w", err)
	}
	return exist, nil
}

// AccountByUsername reads an account that is not removed, or ErrNoAccount.
func (s *AuthStore) AccountByUsername(ctx context.Context, username string) (Account, error) {
	var a Account
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, username, password_hash, totp_sealed, NOT totp_enabled, credential_version FROM accounts WHERE username = $1 AND removed_at IS NULL`, username).
		Scan(&a.ID, &a.Username, &a.PasswordHash, &a.TOTPSealed, &a.TOTPOff, &a.CredentialVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNoAccount
	}
	if err != nil {
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	return a, nil
}

// AcceptTOTPStep records step as the last accepted TOTP step of the account, only if it is later
// than the one recorded. It reports false for a replay (that step or an earlier one); of two
// concurrent uses of one step exactly one is accepted.
func (s *AuthStore) AcceptTOTPStep(ctx context.Context, accountID string, step int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE accounts SET totp_last_step = $2 WHERE id = $1 AND removed_at IS NULL AND (totp_last_step IS NULL OR totp_last_step < $2)`,
		accountID, step)
	if err != nil {
		return false, fmt.Errorf("accept TOTP step: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// TurnTOTPOn turns the account's TOTP on and records step, the step of the code that confirmed it, as the last
// accepted one, only while TOTP is off and only for a step later than the last accepted one. It reports false
// otherwise. version is the account's credential version as read when the password was checked: a removal or a
// change of the way in since then is ErrAccountChanged.
func (s *AuthStore) TurnTOTPOn(ctx context.Context, accountID string, version int, step int64) (bool, error) {
	return s.turnTOTP(ctx, accountID, version, "turn TOTP on",
		"UPDATE accounts SET totp_enabled = true, totp_last_step = $2 WHERE id = $1 AND NOT totp_enabled AND (totp_last_step IS NULL OR totp_last_step < $2)",
		accountID, step)
}

// TurnTOTPOff turns the account's TOTP off and keeps its sealed secret. It reports false when TOTP
// was already off. version is as for TurnTOTPOn.
func (s *AuthStore) TurnTOTPOff(ctx context.Context, accountID string, version int) (bool, error) {
	return s.turnTOTP(ctx, accountID, version, "turn TOTP off",
		"UPDATE accounts SET totp_enabled = false WHERE id = $1 AND totp_enabled", accountID)
}

func (s *AuthStore) turnTOTP(ctx context.Context, accountID string, version int, what, update string, args ...any) (done bool, err error) {
	err = s.withAccounts(ctx, []string{accountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !asRead(rows, accountID, version) {
			return ErrAccountChanged
		}
		tag, err := tx.Exec(ctx, update, args...)
		done = err == nil && tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("%s: %w", what, err)
	}
	return done, nil
}

// SignInSlot is one reserved sign-in attempt: Allowed is false when the account name or the
// source has used its attempts in the current window.
type SignInSlot = authstate.SignInSlot

// ReserveSignIn takes one attempt from the windows of the account name and of the source, in one statement of
// INSERT ... ON CONFLICT DO UPDATE; a name already past its limit takes none from the source. A window that started
// 5 minutes ago or more starts again at 1. The row locks of that one statement serialize concurrent attempts, so
// the one past the limit always sees it. Refused attempts count too; they never move the window's start.
func (s *AuthStore) ReserveSignIn(ctx context.Context, account, source string) (SignInSlot, error) {
	// A10: the past windows are deleted, so that a stranger's names do not stay; a row that another attempt holds is left.
	if _, err := s.pool.Exec(ctx, `DELETE FROM sign_in_limits WHERE ctid IN (SELECT ctid FROM sign_in_limits
		WHERE window_start + interval '`+signInWindow+`' <= now() FOR UPDATE SKIP LOCKED)`); err != nil {
		return SignInSlot{}, fmt.Errorf("delete the past sign-in windows: %w", err)
	}
	// the source is charged with what the name's window still allows: a refused name costs it nothing
	begins := `
		    window_start = CASE WHEN l.window_start + interval '` + signInWindow + `' <= now() THEN now() ELSE l.window_start END,
		    attempts     = CASE WHEN l.window_start + interval '` + signInWindow + `' <= now() THEN excluded.attempts ELSE l.attempts + excluded.attempts END
		RETURNING kind, window_start, attempts`
	rows, err := s.pool.Query(ctx, `
		WITH a AS (
		INSERT INTO sign_in_limits AS l (kind, key, window_start, attempts) VALUES ('account', $1, now(), 1)
		ON CONFLICT (kind, key) DO UPDATE SET`+begins+`),
		s AS (
		INSERT INTO sign_in_limits AS l (kind, key, window_start, attempts)
		SELECT 'source', $2, now(), CASE WHEN a.attempts > $3 THEN 0 ELSE 1 END FROM a
		ON CONFLICT (kind, key) DO UPDATE SET`+begins+`)
		SELECT * FROM a UNION ALL SELECT * FROM s`, account, source, SignInLimit)
	if err != nil {
		return SignInSlot{}, fmt.Errorf("reserve a sign-in attempt: %w", err)
	}
	defer rows.Close()
	allowed := true
	var accountWindow, sourceWindow time.Time
	seen := 0
	for rows.Next() {
		var kind string
		var window time.Time
		var attempts int
		if err := rows.Scan(&kind, &window, &attempts); err != nil {
			return SignInSlot{}, fmt.Errorf("reserve a sign-in attempt: %w", err)
		}
		if kind == "account" {
			accountWindow = window
			allowed = allowed && attempts <= SignInLimit
		} else {
			sourceWindow = window
			allowed = allowed && attempts <= SourceSignInLimit
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		return SignInSlot{}, fmt.Errorf("reserve a sign-in attempt: %w", err)
	}
	if seen != 2 {
		return SignInSlot{}, fmt.Errorf("reserve a sign-in attempt: %d windows returned, want 2", seen)
	}
	return authstate.NewSignInSlot(allowed, account, source, accountWindow, sourceWindow), nil
}

// ReleaseSignIn gives back the attempt of a successful sign-in, in one statement and only to the
// window it was taken from, so only failures hold a window.
func (s *AuthStore) ReleaseSignIn(ctx context.Context, slot SignInSlot) error {
	account, accountWindow, source, sourceWindow := slot.Reservation()
	_, err := s.pool.Exec(ctx, `
		UPDATE sign_in_limits SET attempts = attempts - 1
		 WHERE attempts > 0
		   AND ((kind = 'account' AND key = $1 AND window_start = $2) OR (kind = 'source' AND key = $3 AND window_start = $4))`,
		account, accountWindow, source, sourceWindow)
	if err != nil {
		return fmt.Errorf("release a sign-in attempt: %w", err)
	}
	return nil
}

// SessionRecord is a live session.
type SessionRecord = authstate.SessionRecord

// CreateSession stores a new session by the digest of its token, with the line that the account signed in: both or
// neither. The clocks are the database's. version is the account's credential version as read when the password was
// checked: a removal, or a change of the way in since then, is ErrAccountChanged.
func (s *AuthStore) CreateSession(ctx context.Context, accountID string, version int, tokenDigest []byte, csrf string) error {
	err := s.withAccounts(ctx, []string{accountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !asRead(rows, accountID, version) {
			return ErrAccountChanged
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO sessions (token_digest, account_id, csrf) VALUES ($1, $2, $3)`, tokenDigest, accountID, csrf); err != nil {
			return err
		}
		return insertDone(ctx, tx, Act{ActorID: accountID, Via: "sign_in", Act: string(did.SignedIn)}, "")
	})
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// insertDone writes a line and its result "done" in the transaction of the work.
func insertDone(ctx context.Context, tx pgx.Tx, a Act, subjectID string) error {
	id, err := InsertAct(ctx, tx, a)
	if err != nil {
		return err
	}
	return InsertActEnd(ctx, tx, ActEnd{ActID: id, Step: did.Work, Result: did.Result{Outcome: did.Done, SubjectID: subjectID}})
}

// LiveSession reads a session that is not revoked, is live on the database clock and is of an account that is not
// removed, or ErrNoSession. It only reads. Its two expiry times are session_live's bounds (migration 016: 24 hours
// idle, 7 days at most; console v2 S3b).
func (s *AuthStore) LiveSession(ctx context.Context, tokenDigest []byte) (SessionRecord, error) {
	var r SessionRecord
	ctx, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	err := s.pool.QueryRow(ctx, `
		SELECT s.account_id::text, a.username, s.csrf, a.is_first,
		       s.last_activity_at + interval '24 hours', s.created_at + interval '7 days', a.totp_enabled
		  FROM sessions s JOIN accounts a ON a.id = s.account_id
		 WHERE s.token_digest = $1 AND s.revoked_at IS NULL AND a.removed_at IS NULL
		   AND session_live(s.created_at, s.last_activity_at, clock_timestamp())`, tokenDigest).
		Scan(&r.AccountID, &r.Username, &r.CSRF, &r.First, &r.IdleExpires, &r.AbsoluteExpires, &r.TOTP)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionRecord{}, ErrNoSession
	}
	if err != nil {
		return SessionRecord{}, fmt.Errorf("read session: %w", err)
	}
	return r, nil
}

// RenewSession moves the last activity of a live, unrevoked session to now. It never moves the
// creation time (the absolute deadline) and never revives an expired or revoked session; a
// revocation that commits first makes this one statement change nothing.
func (s *AuthStore) RenewSession(ctx context.Context, tokenDigest []byte) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE sessions SET last_activity_at = clock_timestamp()
		 WHERE token_digest = $1 AND revoked_at IS NULL
		   AND session_live(created_at, last_activity_at, clock_timestamp())`, tokenDigest)
	if err != nil {
		return false, fmt.Errorf("renew session: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeSession ends a session for good (sign-out).
func (s *AuthStore) RevokeSession(ctx context.Context, tokenDigest []byte) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE sessions SET revoked_at = clock_timestamp() WHERE token_digest = $1 AND revoked_at IS NULL`, tokenDigest)
	if err != nil {
		return false, fmt.Errorf("revoke session: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// NewBearer is a bearer token to store. Its kind is "cli", "pm" or "agent" (authstate.ValidateBearerKind).
type NewBearer = authstate.NewBearer

// BearerRecord is a live bearer token.
type BearerRecord = authstate.BearerRecord

// CreateBearer stores a token that expires TTL after now on the database clock, and returns that
// expiry. A kind other than "cli", "pm" or "agent" is ErrBearerKind and a TTL outside (0, authstate.MaxBearerTTL] is
// ErrBearerTTL; both are checked before any SQL.
func (s *AuthStore) CreateBearer(ctx context.Context, b NewBearer) (time.Time, error) {
	if err := authstate.ValidateBearerKind(b.Kind); err != nil {
		return time.Time{}, err
	}
	if err := authstate.ValidateBearerTTL(b.TTL); err != nil {
		return time.Time{}, err
	}
	var expires time.Time
	err := s.withAccounts(ctx, []string{b.AccountID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, b.AccountID) {
			return ErrAccountChanged
		}
		if b.SessionDigest != nil {
			if err := sessionLive(ctx, tx, b.SessionDigest, b.AccountID); err != nil {
				return err
			}
		}
		// both times are written as of the transaction's start; bearer_tokens_made moves them to the insert
		return tx.QueryRow(ctx, `
			INSERT INTO bearer_tokens (id, account_id, secret_digest, kind, expires_at)
			VALUES ($1, $2, $3, $5, now() + $4 * interval '1 microsecond') RETURNING expires_at`,
			b.ID, b.AccountID, b.SecretDigest, b.TTL.Microseconds(), b.Kind).Scan(&expires)
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("create bearer token: %w", err)
	}
	return expires, nil
}

// sessionLive is ErrNoSession unless the digest is of a session of the account that is live now.
func sessionLive(ctx context.Context, tx pgx.Tx, digest []byte, accountID string) error {
	var live bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sessions WHERE token_digest = $1 AND account_id = $2
		AND revoked_at IS NULL AND session_live(created_at, last_activity_at, clock_timestamp()))`, digest, accountID).Scan(&live); err != nil {
		return err
	}
	if !live {
		return ErrNoSession
	}
	return nil
}

// LiveBearer reads an unrevoked, unexpired token of an account that is not removed, by id, or ErrNoBearer. It only reads.
func (s *AuthStore) LiveBearer(ctx context.Context, id string) (BearerRecord, error) {
	var r BearerRecord
	ctx, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	err := s.pool.QueryRow(ctx, `
		SELECT b.account_id::text, a.username, b.kind, b.secret_digest FROM bearer_tokens b JOIN accounts a ON a.id = b.account_id
		 WHERE b.id = $1 AND b.revoked_at IS NULL AND a.removed_at IS NULL AND b.expires_at > clock_timestamp()`, id).
		Scan(&r.AccountID, &r.Username, &r.Kind, &r.SecretDigest)
	if errors.Is(err, pgx.ErrNoRows) {
		return BearerRecord{}, ErrNoBearer
	}
	if err != nil {
		return BearerRecord{}, fmt.Errorf("read bearer token: %w", err)
	}
	return r, nil
}

// RevokePMBearer revokes an unrevoked token of kind pm by id, never a cli token. It reports false
// when there is no such token.
func (s *AuthStore) RevokePMBearer(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bearer_tokens SET revoked_at = clock_timestamp() WHERE id = $1 AND kind = 'pm' AND revoked_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("revoke pm bearer token: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeAgentBearer revokes an unrevoked token of kind agent by id, never a cli or pm token. It
// reports false when there is no such token.
func (s *AuthStore) RevokeAgentBearer(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bearer_tokens SET revoked_at = clock_timestamp() WHERE id = $1 AND kind = 'agent' AND revoked_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("revoke agent bearer token: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeCLIBearer revokes an unrevoked token of kind cli by id, never a pm token, without a
// session. It reports false when there is no such token.
func (s *AuthStore) RevokeCLIBearer(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bearer_tokens SET revoked_at = clock_timestamp() WHERE id = $1 AND kind = 'cli' AND revoked_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("revoke cli bearer token: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// BearerRevoked reports whether id is a token of kind that was revoked.
func (s *AuthStore) BearerRevoked(ctx context.Context, id, kind string) (bool, error) {
	return s.exists(ctx, "SELECT EXISTS (SELECT 1 FROM bearer_tokens WHERE id = $1 AND kind = $2 AND revoked_at IS NOT NULL)", id, kind)
}

// BearerAccount is the account a bearer token is of, revoked or not.
func (s *AuthStore) BearerAccount(ctx context.Context, id string) (account string, err error) {
	err = s.pool.QueryRow(ctx, "SELECT account_id FROM bearer_tokens WHERE id = $1", id).Scan(&account)
	return account, err
}

// RunnerTokenRevoked reports whether id is a runner token that was revoked.
func (s *AuthStore) RunnerTokenRevoked(ctx context.Context, id string) (bool, error) {
	return s.exists(ctx, "SELECT EXISTS (SELECT 1 FROM vessel_runner_tokens WHERE id = $1 AND revoked_at IS NOT NULL)", id)
}

// RunnerRetired reports whether id is a runner that was retired.
func (s *AuthStore) RunnerRetired(ctx context.Context, id string) (bool, error) {
	return s.exists(ctx, "SELECT EXISTS (SELECT 1 FROM vessel_runners WHERE id = $1 AND retired_at IS NOT NULL)", id)
}

func (s *AuthStore) exists(ctx context.Context, query string, args ...any) (bool, error) {
	ctx, cancel := BeginActWithin(ctx) // a read for the line alone: it holds no command and no request
	defer cancel()
	var found bool
	if err := s.pool.QueryRow(ctx, query, args...).Scan(&found); err != nil {
		return false, fmt.Errorf("read what was taken away: %w", err)
	}
	return found, nil
}

// RevokeBearer revokes a token of the account. It reports false when the account has no such
// unrevoked token.
func (s *AuthStore) RevokeBearer(ctx context.Context, accountID, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bearer_tokens SET revoked_at = clock_timestamp() WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL`,
		id, accountID)
	if err != nil {
		return false, fmt.Errorf("revoke bearer token: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
