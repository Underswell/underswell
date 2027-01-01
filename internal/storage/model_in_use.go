package storage

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/position"
)

// ModelInUseError refuses a removal: the assignment that holds now names the model for Roles, or Count tasks may
// still open an attempt with it, the first of them in Tasks.
type ModelInUseError struct {
	Name  string
	Roles []AssignmentKey
	Count int
	Tasks []string
	Unit  bool // it is this installation's own model, which is never removed
}

func (e *ModelInUseError) Error() string {
	var where []string
	for _, k := range e.Roles {
		where = append(where, k.Product+" "+k.Role)
	}
	if e.Unit {
		where = append(where, "this installation's own model")
	}
	if e.Count > 0 {
		where = append(where, fmt.Sprintf("%d task(s): %s", e.Count, strings.Join(e.Tasks, ", ")))
	}
	return fmt.Sprintf("the model %s is in use: %s", e.Name, strings.Join(where, "; "))
}

// Steps gives the assignment key of each step of the product that takes this input, in the workflow's order
// (engine.StepKeys).
type Steps func(productInput []byte) ([]AssignmentKey, error)

// holder is one row of model_holders; TaskID is "" for the assignment that holds now.
type holder struct {
	TaskID          string
	Input           []byte
	Entries, Phases []byte
}

// add notes what h holds of name. A task holds it while its workflow may still open an attempt, or has one open,
// on a step from the first one not settled whose entry names it: the engine's own rule (position.Derive), under which
// only a complete or a failed workflow, or a history it refuses, opens nothing more. An input no product takes opens
// nothing either.
func (e *ModelInUseError) add(h holder, steps Steps) error {
	var entries []struct{ Product, Role, Model string }
	var phases []position.Phase
	if err := json.Unmarshal(h.Entries, &entries); err != nil {
		return fmt.Errorf("read the entries: %w", err)
	}
	if err := json.Unmarshal(h.Phases, &phases); err != nil {
		return fmt.Errorf("read the phases: %w", err)
	}
	var keys []AssignmentKey
	for _, x := range entries {
		if x.Model == e.Name {
			keys = append(keys, AssignmentKey{Product: x.Product, Role: x.Role})
		}
	}
	if h.TaskID == "" {
		e.Roles = keys
		return nil
	}
	of, err := steps(h.Input)
	if err != nil || len(phases) > len(of) {
		return nil
	}
	pos, err := position.Derive(len(of), phases)
	if err != nil || pos.State == position.Complete || pos.State == position.Failed {
		return nil
	}
	if slices.ContainsFunc(of[len(phases):], func(k AssignmentKey) bool { return slices.Contains(keys, k) }) {
		if e.Count++; len(e.Tasks) < 5 {
			e.Tasks = append(e.Tasks, h.TaskID)
		}
	}
	return nil
}
