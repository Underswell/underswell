package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"underswell/internal/draincheck"
	"underswell/internal/models"
	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// taskOpener is the one method of the progress port this command uses.
type taskOpener interface {
	TaskOpen(ctx context.Context, taskID string) (bool, error)
}

// taskReads are the two reads of stored tasks this command uses: the enumeration and one task.
type taskReads interface {
	TaskIDs(ctx context.Context) ([]string, error)
	Task(ctx context.Context, id string) (storage.Task, error)
}

// dbStore is the check's Store over one uw_reader pool: the task enumeration and the settled
// reads, and TaskOpen as the one live read. It never writes: the login has no write grant.
// products is the set a task's own product is selected from.
type dbStore struct {
	tasks    taskReads
	open     taskOpener
	settled  *storage.SettledReader
	products product.Set
}

func (s dbStore) TaskIDs(ctx context.Context) ([]string, error) { return s.tasks.TaskIDs(ctx) }
func (s dbStore) TaskOpen(ctx context.Context, id string) (bool, error) {
	return s.open.TaskOpen(ctx, id)
}
func (s dbStore) Phases(ctx context.Context, id string) ([]position.Phase, error) {
	return s.settled.Phases(ctx, id)
}
func (s dbStore) Unverified(ctx context.Context) ([]string, error) { return s.settled.Unverified(ctx) }

// TaskSteps is the number of steps of the workflow of the task's own product: the one product of the
// set that takes the task's stored input, the engine's own rule, so a task of the three-step
// workflow is judged against three steps whatever workflow the release names. A task no product
// takes, or taken by two, is draincheck.ErrTaskWorkflowUnknown; a failed read is not.
func (s dbStore) TaskSteps(ctx context.Context, id string) (int, error) {
	t, err := s.tasks.Task(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("read a task: %w", err)
	}
	p, err := s.products.SelectStored(storedProducts, t.ProductInput)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", draincheck.ErrTaskWorkflowUnknown, err)
	}
	return len(p.Steps()), nil
}

// CurrentAssignment is the current model assignment through the settled reader.
func (s dbStore) CurrentAssignment(ctx context.Context) ([]models.Entry, bool, error) {
	cur, err := s.settled.CurrentAssignment(ctx)
	return cur.Entries, cur.ID != 0, err
}

// newDBStore is the one construction of the check's store: the reads it is given and knownProducts, the
// set a task's own product is selected from. openStore uses it, so a test of it tests the real wiring.
func newDBStore(tasks taskReads, open taskOpener, settled *storage.SettledReader) dbStore {
	return dbStore{tasks: tasks, open: open, settled: settled, products: knownProducts}
}

// openStore reads the reader password from the manifest's file path, connects to the manifest's
// cluster as uw_reader and checks the login. The password is cleared after use and never printed;
// an error names no value. A login other than uw_reader is draincheck.ErrReaderRole.
func openStore(ctx context.Context, m draincheck.Manifest) (draincheck.Store, func(), error) {
	pw, err := os.ReadFile(m.ReaderPasswordFile)
	if err != nil {
		return nil, nil, errors.New("the reader password file cannot be read")
	}
	conn := storage.Conn{Host: m.Cluster.Host, Port: m.Cluster.Port, Database: m.Cluster.Database, User: storage.RoleReader, Password: strings.TrimSpace(string(pw))}
	clear(pw)
	pool, err := storage.Connect(ctx, conn, storage.SchemaName)
	conn.Password = ""
	if err != nil {
		return nil, nil, fmt.Errorf("connect to %s", m.Cluster)
	}
	db, err := storage.NewReaderDB(ctx, pool)
	if err != nil {
		pool.Close()
		if errors.Is(err, storage.ErrWrongLogin) {
			return nil, nil, draincheck.ErrReaderRole
		}
		return nil, nil, fmt.Errorf("check the login on %s", m.Cluster)
	}
	return newDBStore(db.TaskReader(), storage.NewProgressReaderOf(db), db.SettledReader()), pool.Close, nil
}
