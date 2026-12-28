package server

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/engine"
	"underswell/internal/prep"
	"underswell/internal/sandbox"
)

func (h *depsHost) has(volume string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.issued[volume]
}

// issue makes a lock volume known to this host: from then on it, and only it, is committed from and released.
func (h *depsHost) issue(volume string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.issued == nil {
		h.issued = map[string]bool{}
	}
	h.issued[volume] = true
}

// kept reports whether prep's error says that it could not remove the cache volume it made: that volume still exists.
func kept(err error, volume string) bool {
	return volume != "" && strings.Contains(err.Error(), "prep: the cache volume "+volume+" was not removed")
}

// recipeFailed is true only for a preparation whose recipe ended with prep.NpmRefusedExit, the one status that the lock recipe gives when npm
// itself exited on its own, and whose error is exactly prep's whole diagnostic of that exit with the denied hosts the preparation reported
// (prep.RecipeFailure): any other status (uw-prep's own failures, a failed copy, a signal), any other text, a suffix that is empty or unrelated, and any error
// joined to another is an infrastructure problem, never a judgment of npm.
func recipeFailed(err error, version string, out prep.Outcome) bool {
	return out.Exit == prep.NpmRefusedExit && err.Error() == prep.RecipeFailure(version, out.Exit, out.Denied)
}

// commit runs the lock-commit helper, in the core image, on the volume this host made for the attempt.
func (h *depsHost) commit(ctx context.Context, req engine.LockCommitRequest) (engine.LockCommitResult, error) {
	if !h.has(req.Volume) {
		return engine.LockCommitResult{}, fmt.Errorf("server: the volume %q is not one this lock run made", short(req.Volume))
	}
	res, err := h.commitOf(ctx, req.Attempt, req.Volume, h.core, sandbox.LockInput{Head: req.Head, SHA256: req.SHA256, Blob: req.Blob, Env: req.Env})
	if err == nil {
		err = ctx.Err() // a cancelled run publishes no commit, whatever the helper answered
	}
	if err != nil {
		return engine.LockCommitResult{}, err
	}
	return engine.LockCommitResult{Commit: res.Commit, Tree: res.Tree}, nil
}

// release removes the volume that held the new lock; a volume this host did not make is never touched, and one whose removal failed stays listed.
func (h *depsHost) release(ctx context.Context, volume string) error {
	if !h.has(volume) {
		return fmt.Errorf("server: the volume %q is not one this lock run made", short(volume))
	}
	if _, err := h.docker.Run(ctx, nil, "volume", "rm", volume); err != nil {
		return fmt.Errorf("server: docker volume rm %s failed: %w", volume, err)
	}
	h.mu.Lock()
	delete(h.issued, volume)
	h.mu.Unlock()
	return nil
}
