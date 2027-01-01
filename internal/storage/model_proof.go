package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"underswell/internal/models"
)

// A proof of one name: asked once by its id, ended once, one open at a time.
type ModelProof struct{ ID, Runtime, Name, Effort, AccountID, Result, Words string }

var (
	// ErrProofBusy: another proof is open.
	ErrProofBusy = errors.New("another proof is open")
	// ErrProofConflict: the id was used for another request.
	ErrProofConflict = errors.New("the id of a proof names another request")
	// ErrOtherProvider: a name belongs to one provider for ever.
	ErrOtherProvider = errors.New("the name belongs to another provider")
)

const proofColumns = "SELECT id::text, runtime, name, effort, account_id::text, coalesce(result, ''), coalesce(words, '') FROM model_proofs WHERE id = $1"

// ReserveProof stores p as open, against its name's live row if any, and says whether it did: a
// false means that this same request is stored already, and the proof returned is that one.
func (w *ModelListWriter) ReserveProof(ctx context.Context, p ModelProof) (ModelProof, bool, error) {
	if err := models.ValidateName(p.Runtime, p.Name); err != nil {
		return ModelProof{}, false, err
	}
	var got ModelProof
	var fresh bool
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", modelsLockKey); err != nil {
			return fmt.Errorf("lock the list of models: %w", err)
		}
		var other bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM model_rows WHERE name = $1 AND runtime <> $2)", p.Name, p.Runtime).Scan(&other); err != nil {
			return fmt.Errorf("read the name's provider: %w", err)
		}
		if other {
			return ErrOtherProvider
		}
		tag, err := tx.Exec(ctx, "INSERT INTO model_proofs (id, runtime, name, effort, account_id, row_id) VALUES ($1, $2, $3, $4, $5,"+
			" (SELECT id FROM model_rows WHERE name = $3 AND removed_at IS NULL)) ON CONFLICT DO NOTHING", p.ID, p.Runtime, p.Name, p.Effort, p.AccountID)
		if err != nil {
			return fmt.Errorf("store the proof: %w", err)
		}
		fresh = tag.RowsAffected() == 1
		got, err = oneProof(tx.QueryRow(ctx, proofColumns, p.ID))
		if errors.Is(err, ErrUnknown) {
			return ErrProofBusy
		}
		if err == nil && (got.Runtime != p.Runtime || got.Name != p.Name || got.Effort != p.Effort || got.AccountID != p.AccountID) {
			return ErrProofConflict
		}
		return err
	})
	if err != nil {
		return ModelProof{}, false, err
	}
	return got, fresh, nil
}

// Proof reads one proof; ErrUnknown when there is none.
func (w *ModelListWriter) Proof(ctx context.Context, id string) (ModelProof, error) {
	return oneProof(w.pool.QueryRow(ctx, proofColumns, id))
}

func oneProof(r pgx.Row) (ModelProof, error) {
	var p ModelProof
	switch err := r.Scan(&p.ID, &p.Runtime, &p.Name, &p.Effort, &p.AccountID, &p.Result, &p.Words); {
	case errors.Is(err, pgx.ErrNoRows):
		return ModelProof{}, ErrUnknown
	case err != nil:
		return ModelProof{}, fmt.Errorf("read the proof: %w", err)
	}
	return p, nil
}
