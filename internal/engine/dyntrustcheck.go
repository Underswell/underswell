package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// trustAtCreate is the check of a task's create: an image host with no setting refuses the task by name, before
// anything is stored (ErrBadInput); a setting that cannot be read is the engine's own error.
func (d *Dynamic) trustAtCreate(ctx context.Context, pl DynPlan) error {
	_, err := d.consult(ctx, pl)
	if nt := new(toolchain.NotTrusted); errors.As(err, &nt) {
		return fmt.Errorf("engine: %w: %w", ErrBadInput, refuse(prep.Diagnose(prep.StageResolve, err)))
	}
	return err
}

// trustAtStart is the check of an attempt's start: the host that was trusted when the task was made, and no longer
// is, stops the attempt by name, "no longer trusted", instead of reusing an image that may be in the store.
func (d *Dynamic) trustAtStart(ctx context.Context, pl DynPlan) (toolchain.Trust, error) {
	t, err := d.consult(ctx, pl)
	if nt := new(toolchain.NotTrusted); errors.As(err, &nt) {
		return toolchain.Trust{}, refuse(prep.Diagnose(prep.StageResolve, errors.New("toolchain: the image host "+nt.Host+" is no longer trusted: its setting was removed after the task was created")))
	}
	return t, err
}
