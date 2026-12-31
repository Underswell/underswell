package storage

import (
	"context"
	"fmt"
	"time"
)

// The reads of the reports, as uw_reader. Each one lists the records of one project whose event time is in [from,
// to), oldest first. They write nothing; every row they read is immutable. Their signatures name only types older
// than them: internal/api finds them by a type assertion, so the report routes land before these reads do.

// projectTasks is the subquery of the project's task ids ($1).
const projectTasks = `(SELECT id FROM tasks WHERE project = $1)`

// ReportTasks lists the tasks created in [from, to): id, project, instruction, author and creation time.
func (r *SettledReader) ReportTasks(ctx context.Context, project string, from, to time.Time) ([]Task, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, project, instruction, created_by, created_at FROM tasks
		WHERE project = $1 AND created_at >= $2 AND created_at < $3 ORDER BY created_at, id`, project, from, to)
	if err != nil {
		return nil, fmt.Errorf("read the report's tasks: %w", err)
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.Project, &t.Instruction, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("read the report's tasks: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ReportAttempts lists the attempts settled in [from, to), without their usage.
func (r *SettledReader) ReportAttempts(ctx context.Context, project string, from, to time.Time) ([]SettledAttempt, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, task_id::text, ordinal, model, status, reason, COALESCE(final_commit, ''),
		started_at, ended_at, settled_at, ledger_count, last_sequence FROM settled_attempts
		WHERE task_id IN `+projectTasks+` AND settled_at >= $2 AND settled_at < $3 ORDER BY settled_at, id`, project, from, to)
	if err != nil {
		return nil, fmt.Errorf("read the report's attempts: %w", err)
	}
	defer rows.Close()
	out := []SettledAttempt{}
	for rows.Next() {
		var a SettledAttempt
		if err := rows.Scan(&a.ID, &a.TaskID, &a.Ordinal, &a.Model, &a.Status, &a.Reason, &a.FinalCommit,
			&a.StartedAt, &a.EndedAt, &a.SettledAt, &a.LedgerCount, &a.LastSequence); err != nil {
			return nil, fmt.Errorf("read the report's attempts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReportVerdicts lists the verdicts recorded in [from, to) or, when ofSettled, the verdicts of the attempts settled in
// [from, to): attempt, product, step, outcome, gates, reason and time (not the digests, rerun or agreement).
func (r *SettledReader) ReportVerdicts(ctx context.Context, project string, from, to time.Time, ofSettled bool) ([]StoredVerdict, error) {
	rows, err := r.pool.Query(ctx, `SELECT v.attempt_id::text, v.product, v.step, v.outcome, v.gates::text, v.reason, v.judged_at
		FROM settled_verdicts v JOIN settled_attempts a ON a.id = v.attempt_id
		WHERE a.task_id IN `+projectTasks+` AND CASE WHEN $4 THEN a.settled_at ELSE v.judged_at END >= $2
		AND CASE WHEN $4 THEN a.settled_at ELSE v.judged_at END < $3 ORDER BY v.judged_at, v.attempt_id`, project, from, to, ofSettled)
	if err != nil {
		return nil, fmt.Errorf("read the report's verdicts: %w", err)
	}
	defer rows.Close()
	out := []StoredVerdict{}
	for rows.Next() {
		var v StoredVerdict
		var gates string
		if err := rows.Scan(&v.AttemptID, &v.Product, &v.Step, &v.Outcome, &gates, &v.Reason, &v.JudgedAt); err != nil {
			return nil, fmt.Errorf("read the report's verdicts: %w", err)
		}
		v.Gates = []byte(gates)
		out = append(out, v)
	}
	return out, rows.Err()
}

// ReportDecisions lists the decisions recorded in [from, to), with their recorded authority (018).
func (r *SettledReader) ReportDecisions(ctx context.Context, project string, from, to time.Time) ([]StoredDecision, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+decisionColumns+` FROM settled_decisions
		WHERE task_id IN `+projectTasks+` AND decided_at >= $2 AND decided_at < $3 ORDER BY decided_at, id`, project, from, to)
	if err != nil {
		return nil, fmt.Errorf("read the report's decisions: %w", err)
	}
	defer rows.Close()
	out := []StoredDecision{}
	for rows.Next() {
		d, err := scanDecision(rows)
		if err != nil {
			return nil, fmt.Errorf("read the report's decisions: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ReportLandings lists the terminal Land results settled in [from, to), one per decision.
func (r *SettledReader) ReportLandings(ctx context.Context, project string, from, to time.Time) ([]StoredLandingResult, error) {
	rows, err := r.pool.Query(ctx, `SELECT decision_id::text, final_commit, expected_old, outcome, already_there, observed, reason,
		settled_at, coalesce(requested_by::text, ''), coalesce(requested_as, '') FROM settled_landings
		WHERE decision_id IN (SELECT id FROM settled_decisions WHERE task_id IN `+projectTasks+`)
		AND settled_at >= $2 AND settled_at < $3 ORDER BY settled_at, decision_id`, project, from, to)
	if err != nil {
		return nil, fmt.Errorf("read the report's Land results: %w", err)
	}
	defer rows.Close()
	out := []StoredLandingResult{}
	for rows.Next() {
		var l StoredLandingResult
		if err := rows.Scan(&l.DecisionID, &l.FinalCommit, &l.ExpectedOld, &l.Outcome, &l.AlreadyThere, &l.Observed, &l.Reason,
			&l.SettledAt, &l.RequestedBy, &l.RequestedAs); err != nil {
			return nil, fmt.Errorf("read the report's Land results: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
