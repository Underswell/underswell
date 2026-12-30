package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrOtherProject: the failed task is not of the project and target that would run it again.
var ErrOtherProject = errors.New("the task belongs to another project than the open one")

// ErrPlanRunning: the failed task is a try of an entry of a plan that has not ended.
var ErrPlanRunning = errors.New("its plan is still running and tries it again itself")

// RunAgainError: the failed task was already run again, newest as TaskID.
type RunAgainError struct{ TaskID string }

func (e *RunAgainError) Error() string { return "already run again as task " + e.TaskID }

// CreateAgainAndOpenAttempt stores t, the run again of the failed task failedID, and opens its attempt, in one
// transaction that first locks the failed task's row FOR UPDATE: a second request waits there and then finds the first
// one's task. A try of an entry of a plan without an outcome is ErrPlanRunning: the sequencer makes the next try. A later task of the same project, target, instruction and input (the input decides the product) is a
// RunAgainError naming the newest one; another project, target, instruction or input than t's is ErrOtherProject. A refusal writes nothing,
// and the failed task is never updated. The insert is CreateTaskAndOpenAttempt's.
func (s *EngineStore) CreateAgainAndOpenAttempt(ctx context.Context, t NewTask, failedID, engineInstance string) (taskID, attemptID string, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if taskID, attemptID, err = runAgain(ctx, tx, t, failedID, engineInstance); err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", fmt.Errorf("commit: %w", err)
	}
	return taskID, attemptID, nil
}

// runAgain is the run again inside tx, which the caller commits; RetryBosunTask (bosun_retry.go) shares it.
func runAgain(ctx context.Context, tx pgx.Tx, t NewTask, failedID, engineInstance string) (taskID, attemptID string, err error) {
	var same bool
	err = tx.QueryRow(ctx, "SELECT project = $2 AND target_repository IS NOT DISTINCT FROM $3 AND target_ref IS NOT DISTINCT FROM $4 AND instruction = $5 AND product_input IS NOT DISTINCT FROM $6"+
		" FROM tasks WHERE id = $1 FOR UPDATE", append(append([]any{failedID, t.Project}, targetArgsOf(t)...), t.Instruction, productInputOf(t))...).Scan(&same)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", "", ErrTaskNotFound
	case err != nil:
		return "", "", fmt.Errorf("lock task: %w", err)
	case !same:
		return "", "", ErrOtherProject
	}
	var planned bool
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM plan_entry_tasks e WHERE e.task_id = $1 AND NOT EXISTS (SELECT 1 FROM plan_outcomes o WHERE o.plan_id = e.plan_id))", failedID).Scan(&planned)
	switch {
	case err != nil:
		return "", "", fmt.Errorf("read the task's plan: %w", err)
	case planned:
		return "", "", ErrPlanRunning
	}
	// A new statement: it sees what a transaction that held the lock has committed.
	var later string
	err = tx.QueryRow(ctx, "SELECT n.id::text FROM tasks f JOIN tasks n ON n.created_at > f.created_at AND n.project = f.project AND n.instruction = f.instruction"+
		" AND n.target_repository IS NOT DISTINCT FROM f.target_repository AND n.target_ref IS NOT DISTINCT FROM f.target_ref AND n.product_input IS NOT DISTINCT FROM f.product_input"+
		" WHERE f.id = $1 ORDER BY n.created_at DESC LIMIT 1", failedID).Scan(&later)
	switch {
	case err == nil:
		return "", "", &RunAgainError{TaskID: later}
	case !errors.Is(err, pgx.ErrNoRows):
		return "", "", fmt.Errorf("read the later tasks: %w", err)
	}
	err = tx.QueryRow(ctx,
		`WITH task AS (
		     INSERT INTO tasks (project, base_commit, instruction, created_by, target_repository, target_ref, product_input, model_assignment_id, model_assignment_digest)
		     VALUES ($1, $2, $3, $4, $6, $7, $8, (SELECT id FROM model_assignment_current), (SELECT digest FROM model_assignment_current)) RETURNING id, model_assignment_id
		 ), pick AS (SELECT e->>'runtime' AS runtime, e->>'model' AS model, e->>'effort' AS effort
		     FROM model_assignment_current c, jsonb_array_elements(c.entries) e WHERE e->>'product' = $9 AND e->>'role' = $10)
		 INSERT INTO attempt_runs (task_id, engine_instance, phase, runtime, model, effort, slot)
		 SELECT id, $5, 'starting', (SELECT runtime FROM pick), (SELECT model FROM pick),
		   CASE WHEN $9::text = '' AND $10::text = '' THEN NULL WHEN $9::text = '' OR $10::text = '' THEN '' WHEN model_assignment_id IS NULL THEN NULL ELSE coalesce((SELECT effort FROM pick), '') END, $11::smallint FROM task
		 RETURNING task_id::text, id::text`,
		append(append([]any{t.Project, t.BaseCommit, t.Instruction, t.CreatedBy, engineInstance}, targetArgsOf(t)...), productInputOf(t), t.First.Product, t.First.Role, slotOf(t.Slot))...).Scan(&taskID, &attemptID)
	if err != nil {
		return "", "", forKey(createOpenError(err), t.First)
	}
	return taskID, attemptID, nil
}
