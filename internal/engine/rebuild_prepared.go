package engine

import (
	"context"
	"slices"

	"underswell/internal/position"
	"underswell/internal/product"
)

// preparedOnly is the command of the Angular lander's prepared form, which runs the project that was prepared. Its
// static form runs Vitest in web/, which need not be that project.
const preparedOnly = "observer-angular-node"

// preparedRefusal refuses the rebuild of an Angular candidate that was observed in its prepared form: nothing shows
// that the static command runs on the same project. No fresh try follows: the plan stops and the entry has to be
// started again.
func (e *Engine) preparedRefusal(ctx context.Context, src source) error {
	v := src.prod.Dynamic
	if v == nil || !slices.ContainsFunc(v.Tools, func(t product.Tool) bool { return t.Name == preparedOnly }) {
		return nil
	}
	prepared, err := e.ranDynamically(ctx, []position.Phase{{AttemptID: src.final.attempt}})
	if err != nil || !prepared {
		return err
	}
	return notRebuildable(src.task.ID, "it was observed on prepared dependencies, and a rebuild would run Vitest in web/ instead; "+
		"no fresh try follows: the plan stops and the entry has to be started again")
}
