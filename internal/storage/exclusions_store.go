package storage

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The project exclusions (migration 022): the packages a live account leaves out of a project's Python preparation.
// Each revision is one append-only row, written through one port as uw_ledger.

// ExclusionRevision is one revision to store: the project, the revision it replaces (0 for the first), the package
// names as written, the account that stores it and its reason.
type ExclusionRevision struct {
	Project           string
	PrevID            int64
	Packages          []string
	AccountID, Reason string
	Via               string // "session" or "host" (migration 035); "" is "not recorded"
}

// ExclusionWriter is the one port that writes revisions (uw_ledger): one INSERT, so one implicit transaction with the
// trigger that binds it.
type ExclusionWriter struct{ pool *pgxpool.Pool }

// NewExclusionWriterOf is the revision write port over the API's uw_ledger pool.
func NewExclusionWriterOf(d *DecisionDB) *ExclusionWriter { return &ExclusionWriter{pool: d.pool} }

// Store normalizes the names, then stores the revision, or gives ErrExclusionsMoved or ErrExclusionsRefused.
func (w *ExclusionWriter) Store(ctx context.Context, r ExclusionRevision) error {
	names, err := NormalExclusions(r.Packages)
	if err != nil {
		return err
	}
	var prev *int64
	if r.PrevID != 0 {
		prev = &r.PrevID
	}
	_, err = w.pool.Exec(ctx, "INSERT INTO project_exclusions (project, prev_id, packages, account_id, reason, via) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))",
		r.Project, prev, names, r.AccountID, r.Reason, r.Via)
	return exclusionError(err)
}
