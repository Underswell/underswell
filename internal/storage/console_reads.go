package storage

import (
	"context"
	"fmt"
)

// Console v2 S2 and S4: the reads of the model assignment's history and of the operations view, as uw_reader. They
// write nothing; every row they read is immutable (012, 011) or the progress view.

// AssignmentRevisions calls each, newest first, for at most limit revisions (014's settled view) whose id is below
// before; before 0 starts at the newest. A revision is its StoredAssignment, its previous revision's id (0 for the first)
// and the account that stored it. Its signature names only types older than it: internal/api finds it by a type
// assertion, so the console routes land before this read does.
func (r *SettledReader) AssignmentRevisions(ctx context.Context, before int64, limit int, each func(a StoredAssignment, prevID int64, accountID string)) error {
	rows, err := r.pool.Query(ctx, `SELECT id, coalesce(prev_id, 0), digest, account_id::text, reason, stored_at, entries::text
		FROM settled_model_assignment_revisions WHERE $1 = 0 OR id < $1 ORDER BY id DESC LIMIT $2`, before, limit)
	if err != nil {
		return fmt.Errorf("read the model assignment revisions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a StoredAssignment
		var prev int64
		var account, entries string
		if err := rows.Scan(&a.ID, &prev, &a.Digest, &account, &a.Reason, &a.StoredAt, &entries); err != nil {
			return fmt.Errorf("read the model assignment revisions: %w", err)
		}
		if a.Entries, err = decodeEntries(entries); err != nil {
			return fmt.Errorf("revision %d: %w", a.ID, err)
		}
		each(a, prev, account)
	}
	return rows.Err()
}

// ConsolePlans reads every plan, oldest first, as EngineStore.Plans but as uw_reader and with its outcome and reason.
func (r *SettledReader) ConsolePlans(ctx context.Context) ([]StoredPlan, error) {
	rows, err := r.pool.Query(ctx, `SELECT p.id::text, p.project, p.decision_id::text, p.final_commit, p.review_digest,
		p.plan_path, p.entries, o.plan_id IS NOT NULL,
		coalesce(o.outcome, ''), coalesce(o.reason, '') FROM plans p LEFT JOIN plan_outcomes o ON o.plan_id = p.id
		ORDER BY p.registered_at, p.id`)
	if err != nil {
		return nil, fmt.Errorf("read plans: %w", err)
	}
	defer rows.Close()
	out := []StoredPlan{}
	for rows.Next() {
		var p StoredPlan
		if err := rows.Scan(&p.ID, &p.Project, &p.DecisionID, &p.FinalCommit, &p.ReviewDigest, &p.Path, &p.Entries, &p.Ended, &p.Outcome, &p.Reason); err != nil {
			return nil, fmt.Errorf("read plans: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ConsoleEntryTasks reads a plan's entry tries in the order they were created: EngineStore.EntryTasks as uw_reader.
func (r *SettledReader) ConsoleEntryTasks(ctx context.Context, planID string) ([]PlanEntryTask, error) {
	rows, err := r.pool.Query(ctx, `SELECT entry, try, task_id::text FROM plan_entry_tasks WHERE plan_id::text = $1
		ORDER BY created_at, try`, planID)
	if err != nil {
		return nil, fmt.Errorf("read entry tasks: %w", err)
	}
	defer rows.Close()
	out := []PlanEntryTask{}
	for rows.Next() {
		t := PlanEntryTask{PlanEntry: PlanEntry{PlanID: planID}}
		if err := rows.Scan(&t.Entry, &t.Try, &t.TaskID); err != nil {
			return nil, fmt.Errorf("read entry tasks: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OpenAttempts reads every attempt that is not finished, by slot: at most one a slot (017).
func (r *ProgressReader) OpenAttempts(ctx context.Context) ([]Progress, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, task_id::text, phase, started_at, finished, slot FROM attempt_progress
		WHERE NOT finished ORDER BY slot, started_at`)
	if err != nil {
		return nil, fmt.Errorf("read the open attempts: %w", err)
	}
	defer rows.Close()
	out := []Progress{}
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.ID, &p.TaskID, &p.Phase, &p.StartedAt, &p.Finished, &p.Slot); err != nil {
			return nil, fmt.Errorf("read the open attempts: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
