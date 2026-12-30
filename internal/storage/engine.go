package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EngineStore is what the engine does with its database role (uw_engine).
type EngineStore struct{ pool *pgxpool.Pool }

func NewEngineStore(pool *pgxpool.Pool) *EngineStore { return &EngineStore{pool: pool} }

// NewTask is the immutable request a user makes.
type NewTask struct {
	Project, BaseCommit, Instruction, CreatedBy string
	Target                                      Target // the zero Target: no landing target
	// ProductInput is the product's task-fixed input, nil for none. It is written with the task and
	// never updated; the API decodes it strictly before.
	ProductInput []byte
	First        AssignmentKey // the first attempt's entry: the zero key opens it with no selection
	Slot         int           // the execution slot the first attempt opens on (017); 0 is slot 1
}

// MaxProductInput bounds a task's product input, in bytes (the schema's CHECK too).
const MaxProductInput = 16 << 10

// targetArgsOf are the target columns' values: NULL for the zero Target.
func targetArgsOf(t NewTask) []any {
	if t.Target == (Target{}) {
		return []any{nil, nil}
	}
	return []any{t.Target.Repository, t.Target.Ref}
}

// productInputOf is the product_input column's value: NULL for a task without input.
func productInputOf(t NewTask) any {
	if t.ProductInput == nil {
		return nil
	}
	return t.ProductInput
}

// CreateTask stores a task and returns its id.
func (s *EngineStore) CreateTask(ctx context.Context, t NewTask) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO tasks (project, base_commit, instruction, created_by, target_repository, target_ref, product_input, model_assignment_id, model_assignment_digest)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, (SELECT id FROM model_assignment_current), (SELECT digest FROM model_assignment_current)) RETURNING id::text`,
		append(append([]any{t.Project, t.BaseCommit, t.Instruction, t.CreatedBy}, targetArgsOf(t)...), productInputOf(t))...).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create task: %w", err)
	}
	return id, nil
}

// CreateTaskAndOpenAttempt stores a task and opens its attempt on t's slot in one SQL statement: a
// refusal by a one-open index (ErrAttemptOpen, 017: one per slot) leaves neither row written. No
// explicit lock and no transaction; the statement's implicit locks hold.
func (s *EngineStore) CreateTaskAndOpenAttempt(ctx context.Context, t NewTask, engineInstance string) (taskID, attemptID string, err error) {
	err = s.pool.QueryRow(ctx,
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

// StartAttempt opens an attempt on a task. The task row is locked FOR UPDATE and the unique partial
// indexes make a second open attempt impossible anyway, so a caller that loses the race gets
// ErrAttemptOpen. A task with an owner decision is refused with ErrTaskDecided, under the same row
// lock.
func (s *EngineStore) StartAttempt(ctx context.Context, taskID, engineInstance string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM tasks WHERE id = $1 FOR UPDATE`, taskID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrTaskNotFound
		}
		return "", fmt.Errorf("lock task: %w", err)
	}
	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO attempt_runs (task_id, engine_instance, phase) VALUES ($1, $2, 'starting') RETURNING id::text`,
		taskID, engineInstance).Scan(&id)
	if err != nil {
		switch code, _ := pgErrorCode(err); code {
		case "23505":
			return "", ErrAttemptOpen
		case "UW009":
			return "", ErrTaskDecided
		}
		return "", fmt.Errorf("open attempt: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		if code, _ := pgErrorCode(err); code == "23505" {
			return "", ErrAttemptOpen
		}
		return "", fmt.Errorf("commit: %w", err)
	}
	return id, nil
}

// SetPhase records the live phase and a heartbeat of an open attempt.
func (s *EngineStore) SetPhase(ctx context.Context, attemptID, phase string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE attempt_runs SET phase = $2, heartbeat_at = clock_timestamp() WHERE id = $1 AND ended_at IS NULL`,
		attemptID, phase)
	if err != nil {
		return fmt.Errorf("set phase: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrUnknown
	}
	return nil
}

// OpenAttempt is an attempt row that has no end yet.
type OpenAttempt struct{ ID, TaskID string }

// OpenAttempts lists the attempts that were never settled, for the recovery at engine start. The
// engine calls it only while it holds the engine lock, so every row it returns belongs to an
// earlier instance that is gone. It is read-only and uses the SELECT on attempt_runs that uw_engine
// already has.
func (s *EngineStore) OpenAttempts(ctx context.Context) ([]OpenAttempt, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, task_id::text FROM attempt_runs WHERE ended_at IS NULL ORDER BY started_at, id`)
	if err != nil {
		return nil, fmt.Errorf("list open attempts: %w", err)
	}
	defer rows.Close()
	var out []OpenAttempt
	for rows.Next() {
		var a OpenAttempt
		if err := rows.Scan(&a.ID, &a.TaskID); err != nil {
			return nil, fmt.Errorf("scan open attempt: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Settlement is the terminal state of an attempt. The counts, the ordinal and
// the times are filled by the database.
type Settlement struct {
	AttemptID, TaskID string
	Model             string
	Status            string // succeeded | failed | errored
	Reason            string
	FinalCommit       string // empty when there is none
	Usage             []byte // JSON; empty means {}
	Cause             string // why a stopped attempt ended (migration 025); empty is not known
}

// Settle writes the settled record and closes the run in one statement.
func (s *EngineStore) Settle(ctx context.Context, st Settlement) error {
	usage := string(st.Usage)
	if usage == "" {
		usage = "{}"
	}
	if !json.Valid([]byte(usage)) {
		return errors.New("settlement usage is not valid JSON")
	}
	var finalCommit any
	if st.FinalCommit != "" {
		finalCommit = st.FinalCommit
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO attempts (id, task_id, model, status, reason, final_commit, usage, cause) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		st.AttemptID, st.TaskID, st.Model, st.Status, st.Reason, finalCommit, usage, st.Cause)
	if err != nil {
		if code, _ := pgErrorCode(err); code == "UW004" {
			return fmt.Errorf("%w: %v", ErrSettleRefused, err)
		}
		return fmt.Errorf("settle attempt: %w", err)
	}
	return nil
}

// engineLockKey identifies the engine lock inside the database ("uwse").
const engineLockKey int64 = 0x75777365

// EngineLock is the session-level advisory lock that keeps a second engine from
// starting. It lives on a dedicated connection for the life of the process and
// disappears with it if the engine dies.
type EngineLock struct{ conn *pgx.Conn }

// AcquireEngineLock returns ErrEngineRunning if another engine holds the lock.
func AcquireEngineLock(ctx context.Context, engine Conn) (*EngineLock, error) {
	cfg, err := connConfig(engine, SchemaName)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", engine, err)
	}
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, engineLockKey).Scan(&got); err != nil {
		_ = conn.Close(ctx)
		return nil, fmt.Errorf("take engine lock: %w", err)
	}
	if !got {
		_ = conn.Close(ctx)
		return nil, ErrEngineRunning
	}
	return &EngineLock{conn: conn}, nil
}

// Release unlocks the lock and closes the dedicated connection. The unlock frees
// the lock before Release returns. Its error is dropped: the close releases the
// lock too.
func (l *EngineLock) Release(ctx context.Context) {
	if l != nil && l.conn != nil {
		_ = l.unlock(ctx)
		_ = l.conn.Close(ctx)
		l.conn = nil
	}
}

// unlock drops the lock and leaves the connection open.
func (l *EngineLock) unlock(ctx context.Context) error {
	_, err := l.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", engineLockKey)
	return err
}
