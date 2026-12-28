package product

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/writepaths"
)

// MaxInput is the largest task input in bytes; the schema's CHECK holds the same bound.
const MaxInput = 16 << 10

// TaskInput is what a product that takes an input with the task registers; the core stores the bytes and learns no
// product notion from them.
type TaskInput struct {
	// Decode is the product's strict decoding of the input at creation: an error refuses the task; no I/O.
	Decode func(raw []byte) error
	// Writes derives step's (from 0) write paths; the engine alone calls it, to narrow the declaration; no I/O.
	Writes func(raw []byte, step int) ([]string, error)
	// Changes gives what a one-step input adds or changes and removes, where Writes does not name it; nil else; no I/O.
	Changes func(raw []byte) (adds, removes []string, err error)
	// Optional lets a task bring no input, stored as NULL; a present input is still checked.
	Optional bool
	// PlanOf is the plan the input asks to run once its task lands; nil asks none.
	PlanOf func(raw []byte) (plan string, ok bool)
}

// CheckInput is the creation check of a task's input: a product without TaskInput refuses any input, and one with it decodes the input, which must be within MaxInput and present unless Optional.
func CheckInput(p Product, raw []byte) error {
	if p.Input == nil {
		if raw != nil {
			return errors.New("the product takes no input")
		}
		return nil
	}
	if raw == nil && p.Input.Optional {
		return nil
	}
	switch {
	case len(raw) == 0:
		return errors.New("the product needs an input")
	case len(raw) > MaxInput:
		return fmt.Errorf("the input has %d bytes, more than %d", len(raw), MaxInput)
	}
	if err := p.Input.Decode(raw); err != nil {
		return fmt.Errorf("the input: %w", err)
	}
	return nil
}

// StepWrites is the write paths the engine gives step (from 0) of a task with input raw: the
// compiled declaration when the product takes no input or the task brings none, else the
// product's derivation, refused unless it is valid and inside the compiled declaration.
func StepWrites(p Product, raw []byte, step int) ([]string, error) {
	if step < 0 || step >= len(p.Workflow) {
		return nil, fmt.Errorf("the workflow has no step %d", step+1)
	}
	compiled := slices.Clone(p.Workflow[step].Writes)
	if p.Input == nil || raw == nil {
		return compiled, nil
	}
	derived, err := p.Input.Writes(raw, step)
	if err != nil {
		return nil, fmt.Errorf("step %d write paths from the input: %w", step+1, err)
	}
	if err := writepaths.Check(derived); err != nil {
		return nil, fmt.Errorf("step %d write paths from the input: %w", step+1, err)
	}
	for _, d := range derived {
		if !inside(compiled, d) {
			return nil, fmt.Errorf("step %d write path %q from the input is outside the compiled step", step+1, d)
		}
	}
	return slices.Clone(derived), nil
}

// inside reports whether entry d is within the compiled declaration: All covers everything; a
// directory prefix covers itself and every path under it; an exact file covers only itself.
func inside(compiled []string, d string) bool {
	if slices.Equal(compiled, []string{writepaths.All}) {
		return true
	}
	if d == writepaths.All {
		return false
	}
	for _, c := range compiled {
		if d == c || (strings.HasSuffix(c, "/") && strings.HasPrefix(d, c)) {
			return true
		}
	}
	return false
}

// checkInput reports, through bad, a TaskInput without its functions.
func checkInput(in *TaskInput, bad func(format string, args ...any)) {
	if in == nil {
		return
	}
	if in.Decode == nil {
		bad("the product's input has no Decode")
	}
	if in.Writes == nil {
		bad("the product's input has no Writes")
	}
}
