package storage

import (
	"context"
	"fmt"

	"underswell/internal/position"
)

// Phases lists the task's settled attempts in ordinal order, each with its verdict's outcome, or "" when it has none,
// its final commit and its verdict's snapshot digest (what a successor is bound to; "" when there is none): what the
// engine derives the task's workflow position from. One statement over the settled views, so the attempts and verdicts
// come from one snapshot of the database. An open attempt is not settled and is not listed.
func (r *SettledReader) Phases(ctx context.Context, taskID string) ([]position.Phase, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT a.ordinal, a.id::text, a.status, COALESCE(v.outcome, ''), COALESCE(a.final_commit, ''), COALESCE(v.snapshot_digest, '')
		   FROM settled_attempts a LEFT JOIN settled_verdicts v ON v.attempt_id = a.id
		  WHERE a.task_id::text = $1
		  ORDER BY a.ordinal`, taskID)
	if err != nil {
		return nil, fmt.Errorf("read the task's phases: %w", err)
	}
	defer rows.Close()
	var out []position.Phase
	for rows.Next() {
		var p position.Phase
		if err := rows.Scan(&p.Ordinal, &p.AttemptID, &p.Status, &p.Verdict, &p.FinalCommit, &p.SnapshotDigest); err != nil {
			return nil, fmt.Errorf("scan a phase: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PassedTasks lists, in order, the tasks whose settled attempt of the highest ordinal succeeded and
// has a passing verdict: the tasks a multi-step workflow may have left interrupted, which the
// engine logs at start with their retained transfer volumes. The engine derives each one's
// position; this read decides nothing. An open attempt is not settled and does not count.
func (r *SettledReader) PassedTasks(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT task_id FROM (
		    SELECT DISTINCT ON (a.task_id) a.task_id::text AS task_id, a.status, v.outcome
		      FROM settled_attempts a LEFT JOIN settled_verdicts v ON v.attempt_id = a.id
		     ORDER BY a.task_id, a.ordinal DESC) last
		  WHERE status = 'succeeded' AND outcome = 'pass'
		  ORDER BY task_id`)
	if err != nil {
		return nil, fmt.Errorf("read the passed tasks: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan a passed task: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
