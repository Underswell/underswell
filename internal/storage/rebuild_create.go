package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// CreateRebuildAndOpenAttempt writes the rebuild task, its record and its attempt (no model selection, on the
// task's slot) in one transaction, in that order: the record's trigger reads the task, and refuses a task that
// already has an attempt. Any refusal leaves no row.
func (s *EngineStore) CreateRebuildAndOpenAttempt(ctx context.Context, r NewRebuild, engineInstance string) (taskID, attemptID string, err error) {
	var inside error
	err = s.binding(ctx, func(tx pgx.Tx) error {
		taskID, attemptID, inside = createRebuild(ctx, tx, r, engineInstance)
		return inside
	})
	if inside != nil {
		return "", "", inside
	}
	if err != nil {
		return "", "", createOpenError(err)
	}
	return taskID, attemptID, nil
}

// createRebuild is the rebuild's three inserts inside tx.
func createRebuild(ctx context.Context, tx pgx.Tx, r NewRebuild, engineInstance string) (taskID, attemptID string, err error) {
	t := r.Task
	err = tx.QueryRow(ctx,
		"INSERT INTO tasks (project, base_commit, instruction, created_by, target_repository, target_ref, product_input, model_assignment_id, model_assignment_digest) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, (SELECT id FROM model_assignment_current), (SELECT digest FROM model_assignment_current)) RETURNING id::text",
		append(append([]any{t.Project, t.BaseCommit, t.Instruction, t.CreatedBy}, targetArgsOf(t)...), productInputOf(t))...).Scan(&taskID)
	if err != nil {
		return "", "", fmt.Errorf("create the rebuild task: %w", err)
	}
	_, err = tx.Exec(ctx,
		"INSERT INTO task_rebuilds (task_id, source_task_id, source_attempt_id, source_final_commit, old_base, new_base, try) VALUES ($1, $2, $3, $4, $5, $6, $7)",
		taskID, r.SourceTaskID, r.SourceAttemptID, r.SourceFinalCommit, r.OldBase, t.BaseCommit, r.Try)
	if err != nil {
		return "", "", rebuildError(err)
	}
	err = tx.QueryRow(ctx, "INSERT INTO attempt_runs (task_id, engine_instance, phase, slot) VALUES ($1, $2, 'starting', $3::smallint) RETURNING id::text",
		taskID, engineInstance, slotOf(t.Slot)).Scan(&attemptID)
	if err != nil {
		return "", "", createOpenError(err)
	}
	return taskID, attemptID, nil
}
