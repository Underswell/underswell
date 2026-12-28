package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"underswell/internal/product"
)

// A dependency change (slice 5) is a task of a product that declares a DepsLock whose input asks for one with the key
// "dependencies". After the agent's commit is read and before the product's tools run, the engine, in code and with no
// model, has the new lock regenerated and committed on top of the agent's commit, and records it as the dependency-lock
// entry. A task that does not ask for one is not touched by any of this.

// depsMode says whether the attempt's task asks for a dependency change; the error is a refusal of the ask itself.
func depsMode(a *attempt) (bool, error) {
	var in struct{ Dependencies json.RawMessage } // the key in any case, as the product's own decoder reads it
	if !a.prod.HasDepsLock() || json.Unmarshal(a.task.ProductInput, &in) != nil || in.Dependencies == nil {
		return false, nil
	}
	var paths []string
	if err := json.Unmarshal(in.Dependencies, &paths); err != nil || len(paths) != 1 || paths[0] != depsManifest || !slices.Contains(a.prod.DepsLock.Manifests, depsManifest) {
		return true, &DepsRefusal{"input", "a dependency change takes exactly package.json, which the product must declare"}
	}
	return true, nil
}

// depsLock runs the dependency change of a judged attempt, if its task asks for one, and says whether the product's tools may run on
// the final commit: a refusal fails the attempt and a problem errors it, both before any tool.
func (e *Engine) depsLock(ctx context.Context, a *attempt) bool {
	on, err := depsMode(a)
	if !on {
		return true
	}
	var cleanup error
	was := a.killed
	if err == nil {
		err, cleanup = e.depsRun(ctx, a)
		err = depsAlive(ctx, err) // the release ran last, detached: a cancelled run is never a judgment
	}
	if a.killed && !was { // a lost sandbox: no git at the teardown, its record is made now
		a.patch = &patchEntry{Base: a.task.BaseCommit, Final: a.finalCommit, Omitted: []patchOmitted{}, Problem: "the sandbox is not available: a git read timed out or it did not start again"}
	}
	refusal, infra := depsSplit(err)
	switch {
	case refusal != nil && !infra:
		a.fail("dependency change refused (%s)", refusal.Error())
	case err != nil:
		a.problem("dependency lock: %v", err)
	}
	if cleanup != nil {
		a.problem("dependency lock: %v", cleanup)
	}
	return err == nil && cleanup == nil
}

// checkDepsLocks refuses an engine one of whose products declares a dependency lock that is not valid.
func checkDepsLocks(c Config) error {
	var problems []error
	for _, p := range append([]product.Product{c.Product}, c.Products...) {
		if p.HasDepsLock() {
			if err := p.DepsLock.Validate(); err != nil {
				problems = append(problems, fmt.Errorf("engine: product %q: %w", p.Name, err))
			}
		}
	}
	return errors.Join(problems...)
}
