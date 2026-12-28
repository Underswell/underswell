package storage

import (
	"context"
	"fmt"
)

// The sequencer's reads, as uw_engine of its own records and as uw_reader of the landed decisions
// (settled port).

// Plans reads every registered plan, oldest first.
func (s *EngineStore) Plans(ctx context.Context) ([]StoredPlan, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id::text, p.project, p.decision_id::text, p.final_commit, p.review_digest,
		p.plan_path, p.entries, o.plan_id IS NOT NULL FROM plans p LEFT JOIN plan_outcomes o ON o.plan_id = p.id
		ORDER BY p.registered_at, p.id`)
	if err != nil {
		return nil, fmt.Errorf("read plans: %w", err)
	}
	defer rows.Close()
	var plans []StoredPlan
	for rows.Next() {
		var p StoredPlan
		if err := rows.Scan(&p.ID, &p.Project, &p.DecisionID, &p.FinalCommit, &p.ReviewDigest, &p.Path, &p.Entries, &p.Ended); err != nil {
			return nil, fmt.Errorf("read plans: %w", err)
		}
		plans = append(plans, p)
	}
	return plans, rows.Err()
}

// EntryTasks reads a plan's entry tries, in the order they were created.
func (s *EngineStore) EntryTasks(ctx context.Context, planID string) ([]PlanEntryTask, error) {
	rows, err := s.pool.Query(ctx, `SELECT entry, try, task_id::text FROM plan_entry_tasks WHERE plan_id = $1
		ORDER BY created_at, try`, planID)
	if err != nil {
		return nil, fmt.Errorf("read entry tasks: %w", err)
	}
	defer rows.Close()
	var tasks []PlanEntryTask
	for rows.Next() {
		t := PlanEntryTask{PlanEntry: PlanEntry{PlanID: planID}}
		if err := rows.Scan(&t.Entry, &t.Try, &t.TaskID); err != nil {
			return nil, fmt.Errorf("read entry tasks: %w", err)
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// LandedTask is a decision whose landing result is landed, and its task.
type LandedTask struct{ DecisionID, TaskID string }

// LandedTasks reads every landed decision and its task, oldest result first (settled port).
func (r *SettledReader) LandedTasks(ctx context.Context) ([]LandedTask, error) {
	rows, err := r.pool.Query(ctx, `SELECT d.id::text, d.task_id::text FROM settled_landings l
		JOIN settled_decisions d ON d.id = l.decision_id WHERE l.outcome = 'landed' ORDER BY l.settled_at, d.id`)
	if err != nil {
		return nil, fmt.Errorf("read landed tasks: %w", err)
	}
	defer rows.Close()
	var landed []LandedTask
	for rows.Next() {
		var l LandedTask
		if err := rows.Scan(&l.DecisionID, &l.TaskID); err != nil {
			return nil, fmt.Errorf("read landed tasks: %w", err)
		}
		landed = append(landed, l)
	}
	return landed, rows.Err()
}
