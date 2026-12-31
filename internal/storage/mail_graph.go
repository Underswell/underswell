package storage

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"

	"github.com/jackc/pgx/v5"

	"underswell/internal/authstate"
	"underswell/internal/did"
)

// The new pair of Microsoft 365 waits beside the settings in use (users design v3, section 7): it changes nothing of
// them and nothing of their revision until a save puts it in use.

// mailPairBound is what a waiting pair is bound to.
const mailPairBound = "mail:pair"

// lockedPair reads the name of the waiting pair, "" when none waits; lock is " FOR UPDATE" or nothing.
func lockedPair(ctx context.Context, tx pgx.Tx, lock string) (string, bool, error) {
	var certificate []byte
	err := tx.QueryRow(ctx, `SELECT pair_cert FROM mail_settings`+lock).Scan(&certificate)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil || certificate == nil {
		return "", err == nil, err
	}
	return authstate.PairName(certificate), true, nil
}

// SetMailPair keeps a new pair, in the place of the waiting one named seen ("" for none): another one there is
// ErrMailChanged. secret holds the private key and is sealed.
func (s *AuthStore) SetMailPair(ctx context.Context, actorID string, sealer MailSealer, seen string, secret, certificate []byte) error {
	sealed, err := sealer.Seal(mailPairBound, secret)
	if err != nil {
		return errMailSeal
	}
	err = s.withAccounts(ctx, []string{actorID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		// a first pair may write the first row: like a first save, it takes turns with the address changes that found none
		if seen == "" {
			if err := mailSettingsLock(ctx, tx, false); err != nil {
				return err
			}
		}
		name, there, err := lockedPair(ctx, tx, " FOR UPDATE")
		if err != nil {
			return err
		}
		if name != seen {
			return ErrMailChanged
		}
		// who changed the settings stays: only the first row needs a name
		query := `UPDATE mail_settings SET pair_sealed = $2, pair_cert = $3 WHERE $1::uuid IS NOT NULL`
		if !there {
			// of two first pairs at once the second finds the row there
			query = `INSERT INTO mail_settings (changed_by, pair_sealed, pair_cert) VALUES ($1, $2, $3) ON CONFLICT (one) DO NOTHING`
		}
		done, err := tx.Exec(ctx, query, actorID, sealed, certificate)
		if err == nil && done.RowsAffected() != 1 {
			return ErrMailChanged
		}
		if err != nil {
			return err
		}
		act := did.MailPairMade
		if seen != "" {
			act = did.MailPairReplaced
		}
		return mailPairAct(ctx, tx, actorID, act)
	})
	if err != nil {
		return mailFailure(err, errMailSave)
	}
	return nil
}

// mailPairAct records what a person did with the waiting pair: it is no change of how mail is sent.
func mailPairAct(ctx context.Context, tx pgx.Tx, actorID string, act did.Act) error {
	id, err := InsertAct(ctx, tx, Act{ActorID: actorID, Via: "session", Act: string(act)})
	if err != nil {
		return err
	}
	return InsertActEnd(ctx, tx, ActEnd{ActID: id, Step: did.Work,
		Result: did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.SettingThing, ID: "mail", Name: "mail"}}})
}

// DropMailPair forgets the waiting pair named seen (ErrMailChanged when another or none waits) and nothing else; it
// gives the revision, which stays.
func (s *AuthStore) DropMailPair(ctx context.Context, actorID, seen string) (int, error) {
	var revision int
	err := s.withAccounts(ctx, []string{actorID}, func(ctx context.Context, tx pgx.Tx, rows map[string]personRow) error {
		if !present(rows, actorID) {
			return ErrAccountChanged
		}
		name, _, err := lockedPair(ctx, tx, " FOR UPDATE")
		if err != nil {
			return err
		}
		if seen == "" || name != seen {
			return ErrMailChanged
		}
		err = tx.QueryRow(ctx, `UPDATE mail_settings SET pair_sealed = NULL, pair_cert = NULL RETURNING revision`).Scan(&revision)
		if err != nil {
			return err
		}
		return mailPairAct(ctx, tx, actorID, did.MailPairDropped)
	})
	if err != nil {
		return 0, mailFailure(err, errMailSave)
	}
	return revision, nil
}

// MailView reads the settings and both pairs from one row as it is at one moment. What cannot be opened is nil: the
// settings and the revision are read all the same.
func (s *AuthStore) MailView(ctx context.Context, sealer MailSealer) (authstate.MailView, error) {
	r, err := readMail(ctx, s.pool, "")
	if err != nil {
		return authstate.MailView{}, err
	}
	set, err := s.describeMail(ctx, r)
	if err != nil {
		return authstate.MailView{}, err
	}
	v := authstate.MailView{Settings: set}
	if r.sealed != nil {
		if v.Secret, err = sealer.Open(mailBound(r.Revision), r.sealed); err != nil {
			v.Secret = nil
		}
	}
	if r.pairCert != nil {
		v.Pair = authstate.PairName(r.pairCert)
		if v.PairSecret, err = openPair(sealer, r.pairSealed, r.pairCert, nil); err != nil {
			v.PairSecret = nil
		}
	}
	return v, nil
}

func waitingPair(ctx context.Context, tx pgx.Tx, sealer MailSealer) ([]byte, error) {
	var sealed, certificate []byte
	err := tx.QueryRow(ctx, `SELECT pair_sealed, pair_cert FROM mail_settings`).Scan(&sealed, &certificate)
	return openPair(sealer, sealed, certificate, err)
}

// MailPair opens the waiting pair; nil when none waits.
func (s *AuthStore) MailPair(ctx context.Context, sealer MailSealer) ([]byte, error) {
	var sealed, certificate []byte
	err := s.pool.QueryRow(ctx, `SELECT pair_sealed, pair_cert FROM mail_settings`).Scan(&sealed, &certificate)
	return openPair(sealer, sealed, certificate, err)
}

// openPair opens a waiting secret. Its certificate must be the one kept beside it, which names the pair: else what
// would be used is not what the person was shown.
func openPair(sealer MailSealer, sealed, certificate []byte, err error) ([]byte, error) {
	if errors.Is(err, pgx.ErrNoRows) || err == nil && sealed == nil {
		return nil, nil
	}
	if err != nil {
		return nil, mailFailure(err, errMailRead)
	}
	secret, err := sealer.Open(mailPairBound, sealed)
	if err != nil {
		return nil, errMailOpen
	}
	// a pair is the key's block, then the certificate's
	if _, rest := pem.Decode(secret); !bytes.Equal(rest, certificate) {
		return nil, errMailOpen
	}
	return secret, nil
}
