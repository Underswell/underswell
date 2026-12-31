package storage

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

type (
	MailSettings = authstate.MailSettings
	MailSave     = authstate.MailSave
)

var (
	ErrNoMail           = authstate.ErrNoMail
	ErrMailChanged      = authstate.ErrMailChanged
	ErrMailSecretNeeded = authstate.ErrMailSecretNeeded
	ErrMailInput        = authstate.ErrMailInput
)

type MailSealer = authstate.MailSealer

// What fails beyond the person's own mistakes is told by these alone: a cause may carry what was being handled.
var (
	errMailRead = errors.New("the mail settings cannot be read")
	errMailOpen = errors.New("the mail secret cannot be opened")
	errMailSeal = errors.New("the mail secret cannot be sealed")
	errMailSave = errors.New("the mail settings cannot be saved")
)

// mailFailure is the known error that err is, else otherwise.
func mailFailure(err, otherwise error) error {
	for _, known := range []error{ErrNoMail, ErrMailChanged, authstate.ErrMailPairNeeded, ErrMailSecretNeeded, ErrMailInput, authstate.ErrMailSecretIsUser,
		ErrAccountChanged, errMailOpen, errMailSeal, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	return otherwise
}

// mailWait bounds a transaction of the mail and, apart, its clean-up.
const mailWait = 5 * time.Second

func rollbackMail(ctx context.Context, tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailWait)
	defer cancel()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Error("mail internal error", "what", "give up a transaction", "class", authstate.ErrClass(err))
	}
}

// mailBound is what a secret is bound to: the revision it was saved with.
func mailBound(revision int) string { return "mail:" + strconv.Itoa(revision) }

type mailRow struct {
	MailSettings
	sealed, pairSealed, pairCert []byte
}

// pairName names the waiting pair of the row, "" when none waits.
func (r mailRow) pairName() string {
	if r.pairCert == nil {
		return ""
	}
	return authstate.PairName(r.pairCert)
}

// readMail reads the one row; no row is the zero value.
func readMail(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, lock string) (mailRow, error) {
	var r mailRow
	err := q.QueryRow(ctx, `SELECT coalesce(kind, ''), fields, coalesce(from_address, ''), revision, secret_sealed,
		changed_by::text, changed_at, pair_sealed, pair_cert FROM mail_settings`+lock).
		Scan(&r.Kind, &r.Fields, &r.From, &r.Revision, &r.sealed, &r.ChangedBy, &r.ChangedAt, &r.pairSealed, &r.pairCert)
	if errors.Is(err, pgx.ErrNoRows) {
		return mailRow{}, nil
	}
	if err != nil {
		return mailRow{}, mailFailure(err, errMailRead)
	}
	r.SecretSet = r.sealed != nil
	return r, nil
}

// MailSettings reads how mail is sent, never the secret: with who saved it last and the last test of this revision.
func (s *AuthStore) MailSettings(ctx context.Context) (MailSettings, error) {
	r, err := readMail(ctx, s.pool, "")
	if err != nil {
		return MailSettings{}, err
	}
	return s.describeMail(ctx, r)
}

// describeMail adds to a row who saved it and how its revision was last tried.
func (s *AuthStore) describeMail(ctx context.Context, r mailRow) (MailSettings, error) {
	if r.Kind == "" {
		return r.MailSettings, nil
	}
	err := s.pool.QueryRow(ctx, `SELECT username FROM accounts WHERE id = $1`, r.ChangedBy).Scan(&r.ChangedByName)
	if err != nil {
		return MailSettings{}, mailFailure(err, errMailRead)
	}
	var test authstate.MailTest
	err = s.pool.QueryRow(ctx, `SELECT r.at, r.outcome, r.about FROM act_results r JOIN acts a ON a.id = r.act_id
		WHERE a.act = $1 AND r.thing_id = $2 ORDER BY r.id DESC LIMIT 1`, string(did.MailTestSent), mailBound(r.Revision)).
		Scan(&test.At, &test.Outcome, &test.About)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return MailSettings{}, mailFailure(err, errMailRead)
	default:
		r.LastTest = &test
	}
	return r.MailSettings, nil
}

// RemoveMail forgets how mail is sent, over the revision and the waiting pair ("" for none) the person saw
// (ErrMailChanged), with the line of who did what. The row stays with a new revision, so that an older save is still told apart.
func (s *AuthStore) RemoveMail(ctx context.Context, actorID string, seen int, pair string) (int, error) {
	var revision int
	err := s.withAccounts(ctx, []string{actorID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		old, err := readMail(ctx, tx, " FOR UPDATE")
		if err != nil {
			return err
		}
		if old.Revision != seen || old.pairName() != pair {
			return ErrMailChanged
		}
		if old.Kind == "" {
			return ErrNoMail
		}
		err = tx.QueryRow(ctx, `UPDATE mail_settings SET kind = NULL, fields = '{}', secret_sealed = NULL,
			from_address = NULL, pair_sealed = NULL, pair_cert = NULL, changed_by = $1 RETURNING revision`, actorID).Scan(&revision)
		if err != nil {
			return err
		}
		id, err := InsertAct(ctx, tx, Act{ActorID: actorID, Via: "session", Act: string(did.MailRemoved)})
		if err != nil {
			return err
		}
		return InsertActEnd(ctx, tx, ActEnd{ActID: id, Step: did.Work,
			Result: did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.SettingThing, ID: "mail", Name: "mail"}}})
	})
	if err != nil {
		return 0, mailFailure(err, errMailSave)
	}
	return revision, nil
}

// MailSecret reads the settings and opens the secret, for the sending alone; nil for a relay. ErrNoMail when none.
func (s *AuthStore) MailSecret(ctx context.Context, sealer MailSealer) (MailSettings, []byte, error) {
	r, err := readMail(ctx, s.pool, "")
	if err != nil {
		return MailSettings{}, nil, err
	}
	if r.Kind == "" {
		return MailSettings{}, nil, ErrNoMail
	}
	if r.sealed == nil {
		return r.MailSettings, nil, nil
	}
	secret, err := sealer.Open(mailBound(r.Revision), r.sealed)
	if err != nil {
		return MailSettings{}, nil, errMailOpen
	}
	return r.MailSettings, secret, nil
}

// SaveMailSettings saves over the revision the person saw (ErrMailChanged), with the line of who did what, and
// gives the new revision. A change of kind or of a field asks for the secret again (ErrMailSecretNeeded): the stored
// one never goes to a new place. A kept secret is opened under the old revision and sealed under the new one.
func (s *AuthStore) SaveMailSettings(ctx context.Context, actorID string, sealer MailSealer, in MailSave) (int, error) {
	fields := authstate.CanonicalMailFields(in.Kind, in.Fields)
	// nothing changes that no sender could use
	if err := authstate.CheckMailFields(in.Kind, fields); err != nil {
		return 0, err
	}
	if !authstate.MailAddress(in.From) || in.Kind == authstate.MailRelay && in.Secret != nil {
		return 0, ErrMailInput
	}
	if in.Kind == authstate.MailMicrosoft && in.Secret != nil {
		return 0, ErrMailInput // the pair is made here, never typed
	}
	if in.Secret != nil {
		if err := authstate.CheckMailSecret(in.Kind, fields, in.Secret); err != nil {
			return 0, err
		}
	}
	var revision int
	err := s.withAccounts(ctx, []string{actorID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		// a first save: there is no row to lock against the address changes that found none
		if in.Seen == 0 {
			if err := mailSettingsLock(ctx, tx, false); err != nil {
				return err
			}
		}
		old, err := readMail(ctx, tx, " FOR UPDATE")
		if err != nil {
			return err
		}
		if old.Revision != in.Seen {
			return ErrMailChanged
		}
		var sealed []byte
		used := false
		if in.Kind != authstate.MailRelay {
			secret := in.Secret
			if in.Kind == authstate.MailMicrosoft {
				if old.pairName() != in.Pair {
					return ErrMailChanged
				}
				// a new pair that waits is put in use by this save
				if secret, err = waitingPair(ctx, tx, sealer); err != nil {
					return err
				}
				used = secret != nil
			}
			if secret == nil {
				if old.sealed == nil || old.Kind != in.Kind || !maps.Equal(old.Fields, fields) {
					return authstate.MailSecretAsked(in.Kind)
				}
				if secret, err = sealer.Open(mailBound(old.Revision), old.sealed); err != nil {
					return errMailOpen
				}
			}
			if sealed, err = sealer.Seal(mailBound(old.Revision+1), secret); err != nil {
				return errMailSeal
			}
		}
		query := `UPDATE mail_settings SET kind = $1, fields = $2, secret_sealed = $3, from_address = $4, changed_by = $5
			RETURNING revision`
		if old.Revision == 0 {
			// the first save: of two at once the second finds the row there
			query = `INSERT INTO mail_settings (kind, fields, secret_sealed, from_address, changed_by) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (one) DO NOTHING RETURNING revision`
		}
		err = tx.QueryRow(ctx, query, in.Kind, fields, sealed, in.From, actorID).Scan(&revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMailChanged
		}
		if err != nil {
			return err
		}
		if used {
			if _, err := tx.Exec(ctx, `UPDATE mail_settings SET pair_sealed = NULL, pair_cert = NULL`); err != nil {
				return err
			}
		}
		id, err := InsertAct(ctx, tx, Act{ActorID: actorID, Via: "session", Act: string(did.MailSet)})
		if err != nil {
			return err
		}
		return InsertActEnd(ctx, tx, ActEnd{ActID: id, Step: did.Work,
			Result: did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.SettingThing, ID: "mail", Name: "mail"}}})
	})
	if err != nil {
		return 0, mailFailure(err, errMailSave)
	}
	return revision, nil
}

// MailTestBegin writes the line of a test message of a person before it goes out; until it ends it is not known.
func (s *AuthStore) MailTestBegin(ctx context.Context, actorID string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, errMailSave
	}
	defer rollbackMail(ctx, tx)
	id, err := InsertAct(ctx, tx, Act{ActorID: actorID, Via: "session", Act: string(did.MailTestSent)})
	if err != nil {
		return 0, errMailSave
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, errMailSave
	}
	return id, nil
}

// MailTestEnd writes how a test message ended; the thing says which saved revision it used, when it used one.
func (s *AuthStore) MailTestEnd(ctx context.Context, act int64, revision int, result did.Result) error {
	id := "mail"
	if revision != 0 {
		id = mailBound(revision)
	}
	result.Thing = did.Thing{Kind: did.SettingThing, ID: id, Name: "mail"}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return errMailSave
	}
	defer rollbackMail(ctx, tx)
	if err := InsertActEnd(ctx, tx, ActEnd{ActID: act, Step: did.Work, Result: result}); err != nil {
		return errMailSave
	}
	if err := tx.Commit(ctx); err != nil {
		return errMailSave
	}
	return nil
}
