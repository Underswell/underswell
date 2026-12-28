package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// A later attempt runs with the entry of the revision its task binds, whatever revision is current when
// it opens; the pick reads 014's view settled_model_assignment_revisions in the insert that opens it.

// ErrBadAssignmentKey: the key names a product without a role or a role without a product; nothing
// was read or written.
var ErrBadAssignmentKey = errors.New("the assignment key names a product without a role or a role without a product")

// checkKey refuses a half key; the zero key and a whole key pass.
func checkKey(k AssignmentKey) error {
	if (k.Product == "") != (k.Role == "") {
		return fmt.Errorf("product %q, role %q: %w", k.Product, k.Role, ErrBadAssignmentKey)
	}
	return nil
}

// Selection is what an attempt opened with and the revision its task binds. Runtime, Model and Effort
// are all empty for an attempt opened with no selection; Bound is false for a task that binds none.
type Selection struct {
	Runtime, Model, Effort string
	RevisionID             int64
	RevisionDigest         string
	Bound                  bool
}

// AttemptSelection reads an attempt's selection and its task's binding as uw_engine, or ErrUnknown.
// Both are written by the inserts that open them and never updated, so a read after the open is the open's.
func (s *EngineStore) AttemptSelection(ctx context.Context, attemptID string) (Selection, error) {
	var runtime, model, effort, digest *string
	var id *int64
	err := s.pool.QueryRow(ctx, "SELECT a.runtime, a.model, a.effort, t.model_assignment_id, t.model_assignment_digest"+
		" FROM attempt_runs a JOIN tasks t ON t.id = a.task_id WHERE a.id = $1", attemptID).Scan(&runtime, &model, &effort, &id, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return Selection{}, ErrUnknown
	}
	if err != nil {
		return Selection{}, fmt.Errorf("read the selection of attempt %s: %w", attemptID, err)
	}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	sel := Selection{Runtime: text(runtime), Model: text(model), Effort: text(effort), RevisionDigest: text(digest), Bound: id != nil}
	if id != nil {
		sel.RevisionID = *id
	}
	return sel, nil
}

// startForError maps the open's error as StartAttempt does, and 012's CHECK attempt_runs_selection,
// which refuses a bound task's key with no entry, to ErrNoAssignmentEntry.
func startForError(err error) error {
	switch code, _ := pgErrorCode(err); {
	case noEntry(err):
		return fmt.Errorf("%w: %v", ErrNoAssignmentEntry, pgMessage(err))
	case slotRefused(err):
		return fmt.Errorf("%w: %v", ErrNoSlot, pgMessage(err))
	case code == "23505":
		return ErrAttemptOpen
	case code == "UW009":
		return ErrTaskDecided
	}
	return fmt.Errorf("open attempt: %w", err)
}

// StartAttemptFor opens an attempt on a task as StartAttempt does, under the task row's lock FOR UPDATE,
// with the entry for k of the revision the task binds, picked in the same insert. A task that binds no
// revision opens with no selection (the unit-flag path). A bound task whose revision has no entry for k,
// or the zero key, is refused by 012's CHECK (ErrNoAssignmentEntry, naming k); a half key is
// ErrBadAssignmentKey before any query. A refusal writes nothing. It opens on slot 1.
func (s *EngineStore) StartAttemptFor(ctx context.Context, taskID, engineInstance string, k AssignmentKey) (string, error) {
	return s.StartAttemptOn(ctx, taskID, engineInstance, k, 1)
}

// StartAttemptOn is StartAttemptFor on execution slot slot (017; 0 is slot 1): a slot outside
// 1..MaxSlots is ErrNoSlot, a busy slot ErrAttemptOpen.
func (s *EngineStore) StartAttemptOn(ctx context.Context, taskID, engineInstance string, k AssignmentKey, slot int) (string, error) {
	if err := checkKey(k); err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var one int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM tasks WHERE id = $1 FOR UPDATE", taskID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrTaskNotFound
		}
		return "", fmt.Errorf("lock task: %w", err)
	}
	var id string
	err = tx.QueryRow(ctx, "INSERT INTO attempt_runs (task_id, engine_instance, phase, runtime, model, effort, slot)"+
		" SELECT t.id, $2::text, 'starting', p.runtime, p.model, CASE WHEN t.model_assignment_id IS NULL THEN NULL ELSE coalesce(p.effort, '') END, $5::smallint"+
		" FROM tasks t LEFT JOIN LATERAL (SELECT e->>'runtime' AS runtime, e->>'model' AS model, e->>'effort' AS effort"+
		" FROM settled_model_assignment_revisions r, jsonb_array_elements(r.entries) e"+
		" WHERE r.id = t.model_assignment_id AND r.digest = t.model_assignment_digest AND e->>'product' = $3::text AND e->>'role' = $4::text) p ON true"+
		" WHERE t.id = $1 RETURNING id::text",
		taskID, engineInstance, k.Product, k.Role, slotOf(slot)).Scan(&id)
	if err != nil {
		return "", forKey(startForError(err), k)
	}
	if err := tx.Commit(ctx); err != nil {
		if code, _ := pgErrorCode(err); code == "23505" {
			return "", ErrAttemptOpen
		}
		return "", fmt.Errorf("commit: %w", err)
	}
	return id, nil
}
