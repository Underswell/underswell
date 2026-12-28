package engine

import (
	"context"
	"errors"
	"fmt"
)

// depsRun is the dependency change of one attempt. It returns the primary failure (a refusal or an infrastructure error) and, apart from
// it, the failures of the cleanup after it (the sandbox that did not start, the lock volume that was not removed): neither hides the other.
func (e *Engine) depsRun(ctx context.Context, a *attempt) (primary, cleanup error) {
	p := e.cfg.DepsLock
	if !p.complete() {
		return &DepsRefusal{"ports", "this server cannot regenerate locks"}, nil
	}
	if err := a.prod.DepsLock.Validate(); err != nil {
		return &DepsRefusal{"product", err.Error()}, nil
	}
	before, err := e.depsRead(ctx, a, a.task.BaseCommit)
	if err != nil {
		return err, nil
	}
	paths, err := e.depsChanged(ctx, a, a.task.BaseCommit, a.finalCommit)
	if err != nil {
		return err, nil
	}
	if len(paths) != 1 || paths[0] != depsManifest {
		return &DepsRefusal{"files", "the agent changed " + quoteList(paths) + ", not package.json alone"}, nil
	}
	after, err := e.depsRead(ctx, a, a.finalCommit)
	if err != nil {
		return err, nil
	}
	if before.LockBlob != after.LockBlob { // only package.json changed, so the two trees hold one and the same lock
		return fmt.Errorf("git contradicts itself: the lock is %q at %s and %q at %s, and only package.json changed", before.LockBlob, a.task.BaseCommit, after.LockBlob, a.finalCommit), nil
	}
	if err := depsAlive(ctx, p.Check(before.Files, after.Files)); err != nil {
		return err, nil
	}
	run, err := p.Regenerate(ctx, LockRun{Attempt: a.id, Manifest: after.Files.Manifest, Lock: before.Files.Lock, HasLock: before.Files.HasLock})
	if run.Volume != "" { // a volume the answer names is the engine's to remove, with an error or without
		defer func() {
			rctx, cancel := detached(ctx)
			defer cancel()
			if rerr := p.Release(rctx, run.Volume); rerr != nil {
				cleanup = errors.Join(cleanup, fmt.Errorf("removing the lock volume %s: %w", run.Volume, rerr))
			}
		}()
	}
	if err = depsAlive(ctx, err); err != nil {
		return err, nil
	}
	if run.Volume == "" {
		return errors.New("the lock run named no volume"), nil
	}
	entry, err := depsEntry(after, run) // before any stop: a run that cannot be recorded never reaches the helper
	if err != nil {
		return err, nil
	}
	res, primary, cleanup := e.depsCommit(ctx, a, run)
	if primary = depsAlive(ctx, primary); primary != nil || cleanup != nil {
		return primary, cleanup
	}
	if err := depsAlive(ctx, e.depsVerify(ctx, a, a.finalCommit, after, res, run)); err != nil {
		return err, nil
	}
	e.logf("attempt %s: dependency lock %s committed on %s as %s", a.id, run.SHA256, a.finalCommit, res.Commit)
	if err := ctx.Err(); err != nil { // last, after the log (its writer may cancel): a cancelled run publishes nothing
		return err, nil
	}
	a.finalCommit = res.Commit
	return e.appendRecord(ctx, a, entry), nil
}
