package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The landing outcome. One immutable terminal result per approved decision; the landing service
// writes it through this one port and the settled side reads it back.

var (
	// ErrLandingResultExists: the decision already has its terminal result; nothing was stored.
	ErrLandingResultExists = errors.New("the decision already has a landing result")
	// ErrLandingResultRefused: the result does not bind exactly to an approved decision.
	ErrLandingResultRefused = errors.New("landing result refused")
	// ErrNoLandingResult: the decision has no terminal result.
	ErrNoLandingResult = errors.New("no landing result")
)

// LandingResult is the terminal outcome of landing one approved decision. FinalCommit and ExpectedOld
// repeat the decision's, and the database checks that they do. Observed is the target ref's commit as
// the landing read it ("" when the ref was missing); a landed result has it at the final commit.
// AlreadyThere says that the ref was already at the final commit and nothing was written. Reason says
// why a refused result was refused; a landed one has none. RequestedBy is the account whose land
// request settled it (migration 018); "" is "not recorded" (NULL).
type LandingResult struct {
	DecisionID               string
	FinalCommit, ExpectedOld string
	Outcome                  string // landed | refused
	AlreadyThere             bool
	Observed                 string
	Reason                   string
	RequestedBy              string
	RequestedAs              string // who asked, as the engine knew it (migration 035); "" is "not recorded"
}

// Who a landing was asked as.
const (
	LandingByPerson = "person"
	LandingByBosun  = "bosun"
)

// StoredLandingResult is a result as the settled side reads it back.
type StoredLandingResult struct {
	LandingResult
	SettledAt time.Time
}

// LandingResultWriter is the one port that writes landing results (uw_ledger): one INSERT, so one
// implicit transaction with the trigger that binds it; the unique decision refuses a second result.
type LandingResultWriter struct{ pool *pgxpool.Pool }

func NewLandingResultWriter(pool *pgxpool.Pool) *LandingResultWriter {
	return &LandingResultWriter{pool: pool}
}

// Write stores the result. A decision that already has one gives ErrLandingResultExists.
func (w *LandingResultWriter) Write(ctx context.Context, r LandingResult) error {
	_, err := w.pool.Exec(ctx,
		`INSERT INTO landing_results (decision_id, final_commit, expected_old, outcome, already_there, observed, reason, requested_by, requested_as)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::uuid, NULLIF($9, ''))`,
		r.DecisionID, r.FinalCommit, r.ExpectedOld, r.Outcome, r.AlreadyThere, r.Observed, r.Reason, r.RequestedBy, r.RequestedAs)
	if err == nil {
		return nil
	}
	switch code, constraint := pgErrorCode(err); {
	case code == "23505" && constraint == "landing_results_one_per_decision":
		return fmt.Errorf("%w: %v", ErrLandingResultExists, pgMessage(err))
	case code == "UW007" || code == "23514" || code == "22P02": // no foreign key: the trigger refuses an unknown decision
		return fmt.Errorf("%w: %v", ErrLandingResultRefused, pgMessage(err))
	}
	return fmt.Errorf("write landing result: %w", err)
}

// LandingResult reads the terminal result of a decision (settled port), or ErrNoLandingResult.
func (r *SettledReader) LandingResult(ctx context.Context, decisionID string) (StoredLandingResult, error) {
	var l StoredLandingResult
	err := r.pool.QueryRow(ctx,
		`SELECT decision_id::text, final_commit, expected_old, outcome, already_there, observed, reason, settled_at,
		        coalesce(requested_by::text, ''), coalesce(requested_as, '')
		 FROM settled_landings WHERE decision_id::text = $1`, decisionID).
		Scan(&l.DecisionID, &l.FinalCommit, &l.ExpectedOld, &l.Outcome, &l.AlreadyThere, &l.Observed, &l.Reason, &l.SettledAt,
			&l.RequestedBy, &l.RequestedAs)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredLandingResult{}, ErrNoLandingResult
	}
	if err != nil {
		return StoredLandingResult{}, fmt.Errorf("read landing result: %w", err)
	}
	return l, nil
}
