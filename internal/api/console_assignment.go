package api

import (
	"context"
	"time"

	"underswell/internal/auth"
	"underswell/internal/models"
	"underswell/internal/storage"
)

// The console's model assignment reads through the GET route's read port and stores through the
// POST route's one store (assignmentHandler.apply): the same checks and the same write port.

// ModelRow is a row of the list as the console shows it.
type ModelRow = storage.ModelRow

// AssignmentView is the model assignment as the console shows it: the current revision (ID 0 for
// none), the unit's keys and the runtimes an entry may name.
type AssignmentView struct {
	ID             int64
	Digest, Reason string
	StoredAt       time.Time
	Entries        []models.Entry
	Keys           []models.Key
	Runtimes       []string
	Rows           []ModelRow    // those a new choice may name
	Default        *ModelDefault // what runs while no revision is stored; nil for none
}

func (c *Console) assignmentView(cur storage.StoredAssignment) AssignmentView {
	return AssignmentView{ID: cur.ID, Digest: cur.Digest, Reason: cur.Reason, StoredAt: cur.StoredAt, Entries: cur.Entries,
		Keys: c.as.keys, Runtimes: c.as.runtimes, Default: c.as.def}
}

// Assignment reads the current revision.
func (c *Console) Assignment(ctx context.Context) (AssignmentView, error) {
	cur, err := c.as.reads.CurrentAssignment(ctx)
	if err != nil {
		return AssignmentView{}, err
	}
	v := c.assignmentView(cur)
	if rows, ok := c.as.reads.(modelRows); ok {
		v.Rows, err = rows.ChoosableModels(ctx)
	}
	return v, err
}

// StoreAssignment stores req as p and reads the current revision again. A refusal is an
// *AssignmentRefusal; any other error is a failure whose text must not be shown.
func (c *Console) StoreAssignment(ctx context.Context, p auth.Principal, req AssignmentRequest) (AssignmentView, error) {
	cur, err := c.as.apply(ctx, req, p)
	if err != nil {
		return AssignmentView{}, err
	}
	return c.assignmentView(cur), nil
}
