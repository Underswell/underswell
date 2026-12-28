package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// recoverTransfers settles, at start, the transfer volumes a multi-step workflow left. It runs
// under the engine lock, after the orphans were closed (63c-1) and the unjudged attempts verified
// (63c-2), so every attempt of this database is settled and every task's position is final until an
// explicit run. It never opens an attempt and never launches a model.
//
//   - Cases 1 and 5: a task that is failed or complete has its transfers destroyed through the one
//     cleanup tool, which checks for leftovers.
//   - Case 3 and condition c: a task interrupted after phase k keeps its transfers and is logged
//     with them (none, when its artifact is missing: its explicit run then errors).
//   - Case 6: a volume whose predecessor is not a settled attempt of this database, or one that
//     resolves to no single attempt, is reported and never removed.
//
// A one-step workflow makes no transfer (69 condition b), so nothing is listed. A failure to list
// or to destroy is returned: it refuses the engine, like the other recoveries.
func (e *Engine) recoverTransfers(ctx context.Context) error {
	if !slices.ContainsFunc(e.products(), func(p product.Product) bool { return len(p.Workflow) > 1 }) {
		return nil
	}
	volumes, err := e.cfg.Sandboxes.TransferVolumes(ctx)
	var unresolved *sandbox.UnresolvedTransfersError
	switch {
	case errors.As(err, &unresolved):
		for _, name := range unresolved.Names {
			e.reportTransfer(name, "resolves to no single attempt")
		}
	case err != nil:
		return err
	}
	byTask := map[string][]string{} // task -> predecessor attempts with a volume
	for _, pred := range slices.Sorted(maps.Keys(volumes)) {
		a, err := e.cfg.VerdictReads.Attempt(ctx, pred)
		switch {
		case errors.Is(err, storage.ErrNotSettled):
			e.reportTransfer(volumes[pred], "is not of a settled attempt of this database")
			continue
		case err != nil:
			return fmt.Errorf("the attempt of transfer %s: %w", volumes[pred], err)
		}
		byTask[a.TaskID] = append(byTask[a.TaskID], pred)
	}
	passed, err := e.cfg.VerdictReads.PassedTasks(ctx)
	if err != nil {
		return err
	}
	tasks := slices.Sorted(maps.Keys(byTask))
	for _, id := range passed {
		if !slices.Contains(tasks, id) {
			tasks = append(tasks, id)
		}
	}
	var failed []error
	for _, task := range tasks {
		if err := e.recoverTaskTransfers(ctx, task, byTask[task], volumes); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// recoverTaskTransfers applies the recovery case of one task's derived position to the transfers
// of its predecessors preds.
func (e *Engine) recoverTaskTransfers(ctx context.Context, task string, preds []string, volumes map[string]string) error {
	p, err := e.storedProduct(ctx, task)
	if err != nil {
		return err
	}
	pos, phases, err := e.position(ctx, task, len(p.Workflow))
	if err != nil {
		return err
	}
	switch pos.State {
	case position.Complete, position.Failed:
		var failed []error
		for _, pred := range preds {
			if err := e.cfg.Sandboxes.DestroyTransfer(ctx, pred); err != nil {
				failed = append(failed, fmt.Errorf("task %s: the transfer of attempt %s: %w", task, pred, err))
				continue
			}
			e.logf("recover (actor: engine): task %s is %s; destroyed transfer volume %s", task, pos.State, volumes[pred])
		}
		return errors.Join(failed...)
	case position.Interrupted:
		e.logf("recover (actor: engine): task %s is interrupted after phase %d; retained transfer volumes: %s", task, pos.Done, retained(pos, phases, volumes))
	}
	return nil
}

// retained names the transfer volumes an interrupted task keeps, in phase order, and says which
// phase's is missing: the one its explicit run needs.
func retained(pos position.Position, phases []position.Phase, volumes map[string]string) string {
	var names []string
	for _, p := range phases {
		if v, ok := volumes[p.AttemptID]; ok {
			names = append(names, v)
		}
	}
	last := phases[pos.Done-1].AttemptID
	switch {
	case len(names) == 0:
		return "none"
	case volumes[last] == "":
		return fmt.Sprintf("%s (none for phase %d)", strings.Join(names, ", "), pos.Done)
	}
	return strings.Join(names, ", ")
}

// reportTransfer reports a transfer volume this recovery leaves alone (case 6).
func (e *Engine) reportTransfer(name, why string) {
	e.unknown = append(e.unknown, name)
	e.logf("recover (actor: engine): transfer volume %s %s; not removed", name, why)
}
