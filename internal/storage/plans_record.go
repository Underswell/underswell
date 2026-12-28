package storage

import (
	"context"
	"errors"
	"fmt"
)

// A plan is registered once per landed decision and ends once; the sequencer reads its plans and
// their entry tries back as uw_engine.

var (
	// ErrPlanExists: the decision's plan is already registered (plans_one_per_decision).
	ErrPlanExists = errors.New("the decision's plan is already registered")
	// ErrPlanEnded: the plan already has its outcome (plan_outcomes_one_per_plan).
	ErrPlanEnded = errors.New("the plan already has its outcome")
)

// NewPlan is a plan as it is registered: its landed decision and final commit, the approved
// diff's digest, its directory, and its entries (0: the plan does not decode).
type NewPlan struct {
	Project, DecisionID, FinalCommit, ReviewDigest, Path string
	Entries                                              int
}

// StoredPlan is a registered plan; Ended says it has its outcome. Outcome ("done" or "stopped") and a stop's Reason are
// set by ConsolePlans only.
type StoredPlan struct {
	ID string
	NewPlan
	Ended           bool
	Outcome, Reason string
}

// PlanEntryTask is an entry try and its task.
type PlanEntryTask struct {
	PlanEntry
	TaskID string
}

// RegisterPlan stores a plan and returns its id.
func (s *EngineStore) RegisterPlan(ctx context.Context, p NewPlan) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO plans (project, decision_id, final_commit, review_digest, plan_path, entries)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`, p.Project, p.DecisionID, p.FinalCommit, p.ReviewDigest, p.Path, p.Entries).Scan(&id)
	return id, planError(err, "plans_one_per_decision", ErrPlanExists, "register plan")
}

// EndPlan stores the plan's one outcome: "done", or "stopped" with its reason.
func (s *EngineStore) EndPlan(ctx context.Context, planID, outcome, reason string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO plan_outcomes (plan_id, outcome, reason) VALUES ($1, $2, $3)`, planID, outcome, reason)
	return planError(err, "plan_outcomes_one_per_plan", ErrPlanEnded, "end plan")
}

func planError(err error, constraint string, exists error, what string) error {
	if code, c := pgErrorCode(err); code == "23505" && c == constraint {
		return fmt.Errorf("%w: %v", exists, pgMessage(err))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
