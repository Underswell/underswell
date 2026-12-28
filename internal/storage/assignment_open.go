package storage

import (
	"errors"
	"fmt"

	"underswell/internal/models"
)

// A create statement picks the first attempt's selection from the revision its task binds, in the
// same statement.

// AssignmentKey names the model assignment entry an attempt runs with. The zero key, or any whole key
// while no revision is stored, opens the attempt with no selection (A4-D1 (a): the unit-flag path).
type AssignmentKey = models.Key

// ErrNoAssignmentEntry: the key names a product without a role or a role without a product, or, while a
// revision is stored, the revision the task binds has no entry for it; nothing was stored.
var ErrNoAssignmentEntry = errors.New("the current model assignment has no entry for the key")

// noEntry is true when 012's CHECK attempt_runs_selection refused the open: a key without an entry
// picks no model and no runtime with an empty effort.
func noEntry(err error) bool {
	code, constraint := pgErrorCode(err)
	return code == "23514" && constraint == "attempt_runs_selection"
}

// createOpenError maps the error of the statement that creates a task and opens its attempt.
func createOpenError(err error) error {
	switch code, _ := pgErrorCode(err); {
	case err == nil:
		return nil
	case noEntry(err):
		return fmt.Errorf("%w: %v", ErrNoAssignmentEntry, pgMessage(err))
	case slotRefused(err):
		return fmt.Errorf("%w: %v", ErrNoSlot, pgMessage(err))
	case code == "23505":
		return ErrAttemptOpen
	}
	return fmt.Errorf("create task and open attempt: %w", err)
}

// forKey names the product and role in an ErrNoAssignmentEntry; any other error is returned as it
// is.
func forKey(err error, k AssignmentKey) error {
	if !errors.Is(err, ErrNoAssignmentEntry) {
		return err
	}
	return fmt.Errorf("product %q, role %q: %w", k.Product, k.Role, err)
}
