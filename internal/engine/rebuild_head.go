package engine

import (
	"context"
	"errors"
	"fmt"
)

// ErrNotStale: the target is still at the source's base; nothing is created.
var ErrNotStale = errors.New("the target is still at the task's base: nothing to rebuild")

// rebuildHead checks that the source's landing volume is still there and reads the target's head, which must have
// moved from the source's base. A multi-step source only has its freshness answered: ErrNotStale at its base,
// else ErrMultiStepMoved; it has no landing volume check.
func (e *Engine) rebuildHead(ctx context.Context, sub Submission, src source) (string, error) {
	if src.steps <= 1 {
		volumes, err := e.cfg.Sandboxes.LandingVolumes(ctx)
		if err != nil {
			return "", fmt.Errorf("engine: list the landing volumes: %w", err)
		}
		if _, ok := volumes[src.final.attempt]; !ok {
			return "", notRebuildable(src.task.ID, "the landing volume of its attempt %s is gone", src.final.attempt)
		}
	}
	head, err := e.cfg.Targets.ReadTarget(ctx, sub.ProjectVolume, sub.TargetRef, src.task.BaseCommit)
	switch {
	case e.logMetadata(err, "rebuild of "+src.task.ID):
		return "", fmt.Errorf("engine: %w", ErrUnexpectedMetadata)
	case err != nil:
		return "", fmt.Errorf("engine: the target read failed: %w", err)
	case head == src.task.BaseCommit:
		return "", fmt.Errorf("engine: task %s: %w", src.task.ID, ErrNotStale)
	case src.steps > 1:
		return "", fmt.Errorf("engine: task %s: %w (%d steps; the target is at %s, its base %s)", src.task.ID, ErrMultiStepMoved, src.steps, head, src.task.BaseCommit)
	}
	// A rebuild runs on the server's sandbox image, never a composed one, so a profile's command needs the profile's
	// approved image there: without it nothing is created, and a task at its base was answered above.
	if err := ImageRefusal(src.prod, e.cfg.SandboxImage); err != nil {
		return "", notRebuildable(src.task.ID, "a rebuild prepares nothing: %v", err)
	}
	if err := e.preparedRefusal(ctx, src); err != nil {
		return "", err
	}
	return head, nil
}
