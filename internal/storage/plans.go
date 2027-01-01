package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The Planner sequencer's records, written as uw_engine only. Each entry try gets its task in one
// statement that also opens the attempt, records the try and reads the switch; a plan is registered
// once and ends once.

var (
	// ErrEntryExists: the entry try already has its task (plan_entry_tasks_one_per_try).
	ErrEntryExists = errors.New("the plan entry try already has its task")
	// ErrSwitchOff: the project's Planner switch is off or was never flipped; nothing was stored.
	ErrSwitchOff = errors.New("the Planner switch is off")
)

// PlanEntry names one entry try of a plan: the identity of one create.
type PlanEntry struct {
	PlanID, Entry string
	Try           int
}

// CreatePlanEntryTask stores the task of one entry try, opens its attempt and records the try in
// one statement, which inserts only while the project's switch is on. It takes only the list of
// models' lock; the unique constraints hold, told apart by name. The attempt opens on t's slot
// (017).
func (s *EngineStore) CreatePlanEntryTask(ctx context.Context, t NewTask, e PlanEntry, engineInstance string) (taskID, attemptID string, err error) {
	err = s.boundRow(ctx, []any{&taskID, &attemptID},
		`WITH switch_on AS (
			SELECT 1 FROM planner_switch_current WHERE project = $1::text AND state = 'on'
		 ), task AS (
			INSERT INTO tasks (project, base_commit, instruction, created_by, target_repository, target_ref, product_input, model_assignment_id, model_assignment_digest)
			SELECT $1::text, $2::text, $3::text, $4::text, $6::text, $7::text, $8::bytea,
				(SELECT id FROM model_assignment_current), (SELECT digest FROM model_assignment_current) FROM switch_on RETURNING id, model_assignment_id
		 ), entry AS (
			INSERT INTO plan_entry_tasks (plan_id, entry, try, task_id)
			SELECT $9::uuid, $10::text, $11::integer, id FROM task RETURNING task_id
		 ), pick AS (
			SELECT e->>'runtime' AS runtime, e->>'model' AS model, e->>'effort' AS effort
			FROM model_assignment_current c, jsonb_array_elements(c.entries) e WHERE e->>'product' = $12::text AND e->>'role' = $13::text
		 )
		 INSERT INTO attempt_runs (task_id, engine_instance, phase, runtime, model, effort, slot)
		 SELECT task_id, $5::text, 'starting', (SELECT runtime FROM pick), (SELECT model FROM pick),
			CASE WHEN $12::text = '' AND $13::text = '' THEN NULL WHEN $12::text = '' OR $13::text = '' THEN '' WHEN (SELECT model_assignment_id FROM task) IS NULL THEN NULL ELSE coalesce((SELECT effort FROM pick), '') END, $14::smallint FROM entry
		 RETURNING task_id::text, id::text`,
		append(append([]any{t.Project, t.BaseCommit, t.Instruction, t.CreatedBy, engineInstance}, targetArgsOf(t)...),
			productInputOf(t), e.PlanID, e.Entry, e.Try, t.First.Product, t.First.Role, slotOf(t.Slot))...)
	if err != nil {
		return "", "", forKey(createEntryError(err), t.First)
	}
	return taskID, attemptID, nil
}

// createEntryError is the create statement's one result for a failure. SQ2b: a create's failure is
// told apart by constraint name. (checked)
func createEntryError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSwitchOff
	}
	if noEntry(err) {
		return fmt.Errorf("%w: %v", ErrNoAssignmentEntry, pgMessage(err))
	}
	if slotRefused(err) {
		return fmt.Errorf("%w: %v", ErrNoSlot, pgMessage(err))
	}
	if code, constraint := pgErrorCode(err); code == "23505" {
		switch constraint {
		case "plan_entry_tasks_one_per_try":
			return fmt.Errorf("%w: %v", ErrEntryExists, pgMessage(err))
		case "attempt_runs_one_open_per_slot", "attempt_runs_one_open", "attempt_runs_one_open_per_task": // 001's one_open before 017
			return fmt.Errorf("%w: %v", ErrAttemptOpen, pgMessage(err))
		}
	}
	return fmt.Errorf("create plan entry task: %w", err)
}
