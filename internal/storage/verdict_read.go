package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoVerdict is a settled attempt that has no verdict yet, or an attempt that is not settled.
var ErrNoVerdict = errors.New("the attempt has no verdict")

// StoredVerdict is a verdict as the settled side reads it back.
type StoredVerdict struct {
	Verdict
	JudgedAt time.Time
}

// Verdict reads the verdict of a settled attempt (data-flow contract row 33), or ErrNoVerdict.
func (r *SettledReader) Verdict(ctx context.Context, attemptID string) (StoredVerdict, error) {
	var v StoredVerdict
	var snapshot, rerun *string
	var gates string
	err := r.pool.QueryRow(ctx,
		`SELECT attempt_id::text, evidence_digest, snapshot_digest, product, step, outcome, gates::text, rerun::text, agree, reason, judged_at
		   FROM settled_verdicts WHERE attempt_id = $1`, attemptID).
		Scan(&v.AttemptID, &v.EvidenceDigest, &snapshot, &v.Product, &v.Step, &v.Outcome, &gates, &rerun, &v.Agree, &v.Reason, &v.JudgedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredVerdict{}, ErrNoVerdict
	}
	if err != nil {
		return StoredVerdict{}, fmt.Errorf("read verdict: %w", err)
	}
	if snapshot != nil {
		v.SnapshotDigest = *snapshot
	}
	v.Gates = []byte(gates)
	if rerun != nil {
		v.Rerun = []byte(*rerun)
	}
	return v, nil
}

// Unverified lists, in order, the settled attempts that have a candidate-snapshot entry and no
// verdict: the ones the engine's recovery verifies again at start. An attempt settled before step 3
// has no such entry and is not listed (63c-4).
func (r *SettledReader) Unverified(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT DISTINCT l.attempt_id::text FROM settled_ledger l
		  WHERE l.kind = 'candidate-snapshot'
		    AND NOT EXISTS (SELECT 1 FROM settled_verdicts v WHERE v.attempt_id = l.attempt_id)
		  ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("read unverified attempts: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan unverified attempt: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// VerdictDB is a pool connected as uw_ledger, checked when it is made, from which only the verdict
// write port is built. It is how the verifier receives its write login without a pgx handle of its
// own (the verifier imports no pgx).
type VerdictDB struct{ pool *pgxpool.Pool }

// ledgerRole is the login that writes verdicts.
const ledgerRole = "uw_ledger"

// NewVerdictDB refuses a nil pool and a pool of any login other than uw_ledger.
func NewVerdictDB(ctx context.Context, pool *pgxpool.Pool) (*VerdictDB, error) {
	if err := checkLogin(ctx, pool, ledgerRole, "verdict"); err != nil {
		return nil, err
	}
	return &VerdictDB{pool: pool}, nil
}

// NewVerdictWriterOf is the verdict write port over d. The verdict-port guard allows it, like
// NewVerdictWriter, only in the verifier package.
func NewVerdictWriterOf(d *VerdictDB) *VerdictWriter { return NewVerdictWriter(d.pool) }
