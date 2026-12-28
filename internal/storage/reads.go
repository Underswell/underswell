package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReaderDB is a pool connected as uw_reader, checked when it is made. It is how a reading
// component, such as the API, receives its database: it holds no pgx handle of its own and can only
// build the read ports below.
type ReaderDB struct{ pool *pgxpool.Pool }

// readerRole is the only login a ReaderDB may carry (roles table).
const readerRole = "uw_reader"

// NewReaderDB refuses a nil pool and a pool of any login other than uw_reader.
func NewReaderDB(ctx context.Context, pool *pgxpool.Pool) (*ReaderDB, error) {
	if err := checkLogin(ctx, pool, readerRole, "reader"); err != nil {
		return nil, err
	}
	return &ReaderDB{pool: pool}, nil
}

// ErrWrongLogin is a pool connected as a login other than the one a port requires.
var ErrWrongLogin = errors.New("storage: wrong database login")

// checkLogin refuses a nil pool and a pool connected as any login other than role.
func checkLogin(ctx context.Context, pool *pgxpool.Pool, role, what string) error {
	if pool == nil {
		return fmt.Errorf("storage: nil %s pool", what)
	}
	var user string
	if err := pool.QueryRow(ctx, `SELECT current_user`).Scan(&user); err != nil {
		return fmt.Errorf("storage: %s pool: %w", what, err)
	}
	if user != role {
		return fmt.Errorf("%w: the %s pool is connected as %q, want %s", ErrWrongLogin, what, user, role)
	}
	return nil
}

// SettledReader is the settled read port over this pool.
func (d *ReaderDB) SettledReader() *SettledReader { return NewSettledReader(d.pool) }

// TaskReader reads stored tasks over this pool.
func (d *ReaderDB) TaskReader() *TaskReader { return &TaskReader{pool: d.pool} }

// NewProgressReaderOf is the progress port over this pool. Like NewProgressReader it is a live
// read: the settled-reads guard allows it only where it is allowed.
func NewProgressReaderOf(d *ReaderDB) *ProgressReader { return NewProgressReader(d.pool) }

// Task is a stored task (data-flow contract row 3). It is immutable.
type Task struct {
	ID, Project, BaseCommit, Instruction, CreatedBy string
	Target                                          Target // the zero Target when the task has none
	ProductInput                                    []byte // nil when the task has none
	CreatedAt                                       time.Time
}

// TaskReader reads tasks with the uw_reader login.
type TaskReader struct{ pool *pgxpool.Pool }

// TaskIDs returns the ID of every stored task in ID order, or an error and no IDs: never a truncated
// list. It reads only the tasks table uw_reader already reads.
func (r *TaskReader) TaskIDs(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text FROM tasks ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("read the task ids: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read the task ids: %w", err)
	}
	return ids, nil
}

// Task returns ErrTaskNotFound for an unknown id, a malformed one included.
func (r *TaskReader) Task(ctx context.Context, id string) (Task, error) {
	var t Task
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, project, base_commit, instruction, created_by, COALESCE(target_repository, ''), COALESCE(target_ref, ''), product_input, created_at
		   FROM tasks WHERE id::text = $1`, id).
		Scan(&t.ID, &t.Project, &t.BaseCommit, &t.Instruction, &t.CreatedBy, &t.Target.Repository, &t.Target.Ref, &t.ProductInput, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrTaskNotFound
	}
	if err != nil {
		return Task{}, fmt.Errorf("read task: %w", err)
	}
	return t, nil
}
