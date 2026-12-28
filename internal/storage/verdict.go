package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The verdict store of step 3 (data-flow contract row 33).

var (
	// ErrVerdictExists is a second verdict for an attempt: there is one per attempt, at revision 1.
	ErrVerdictExists = errors.New("the attempt already has a verdict")
	// ErrVerdictRefused is a verdict that does not bind to the attempt's settled evidence (UW005):
	// a wrong evidence digest, or a snapshot digest that is not the candidate-snapshot entry's.
	ErrVerdictRefused = errors.New("verdict refused: it does not bind to the settled evidence")
)

// Verdict is one judgment of a settled attempt.
type Verdict struct {
	AttemptID      string
	EvidenceDigest string // EvidenceDigest of the settled ledger the verdict judged
	SnapshotDigest string // the candidate-snapshot entry's content digest; "" when the attempt has none
	Product, Step  string
	Outcome        string // pass | fail | error
	Gates          []byte // JSON: one {gate, passed, reason} per gate, in order
	Rerun          []byte // JSON: the observer re-run's payload; nil when there was none
	Agree          *bool  // nil when nothing was compared
	Reason         string
}

// VerdictWriter is the one port that writes verdicts (uw_ledger): one INSERT, so one implicit
// transaction with the trigger that binds it to the evidence.
type VerdictWriter struct{ pool *pgxpool.Pool }

func NewVerdictWriter(pool *pgxpool.Pool) *VerdictWriter { return &VerdictWriter{pool: pool} }

// Write stores the verdict of a settled attempt.
func (w *VerdictWriter) Write(ctx context.Context, v Verdict) error {
	_, err := w.pool.Exec(ctx,
		`INSERT INTO verdicts (attempt_id, evidence_digest, snapshot_digest, product, step, outcome, gates, rerun, agree, reason)
		 VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9, $10)`,
		v.AttemptID, v.EvidenceDigest, v.SnapshotDigest, v.Product, v.Step, v.Outcome, string(v.Gates), nullJSON(v.Rerun), v.Agree, v.Reason)
	if err != nil {
		switch code, constraint := pgErrorCode(err); {
		case code == "UW005":
			return fmt.Errorf("%w: %v", ErrVerdictRefused, err)
		case code == "23505" && constraint == "verdicts_pkey":
			return fmt.Errorf("%w: %v", ErrVerdictExists, err)
		}
		return fmt.Errorf("write verdict: %w", err)
	}
	return nil
}

func nullJSON(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}

// EvidenceDigest is the digest of a settled evidence set: sha256 over one line
// "sequence \t kind \t subject \t revision \t digest \n" per entry, in the order given (the
// settled read port gives sequence order). The verdict trigger computes the same in SQL.
func EvidenceDigest(recs []LedgerRecord) string {
	var b strings.Builder
	for _, r := range recs {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%d\t%s\n", r.Sequence, r.Kind, r.Subject, r.Revision, r.Digest)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}
