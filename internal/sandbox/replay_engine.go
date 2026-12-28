package sandbox

import (
	"context"
	"errors"
	"fmt"
)

// Replay replays the source attempt's landing candidate, oldBase..final, onto the rebuild attempt's worktree, which
// must be at head, in the rebuild's replay container (lanes delivery B; estimate lc28). It refuses a container name
// already taken, and removes the container through the one cleanup tool, checked, in every case: a result is never
// returned while the container is left. A conflict is a result with its paths, not an error.
func (e *Engine) Replay(ctx context.Context, rebuild, source, head, oldBase, final string) (ReplayResult, error) {
	args, err := ReplayArgs(rebuild, source, e.Image, e.Checker)
	if err != nil {
		return ReplayResult{}, err
	}
	name := ReplayContainer(rebuild)
	if taken, err := e.existing(ctx, "container", name); err != nil || len(taken) > 0 {
		return ReplayResult{}, stepErrorf("replay container", fmt.Errorf("the name %s is taken or unknown (%v)", name, err))
	}
	if _, err := e.docker(ctx, nil, args...); err != nil {
		found, unanswered := e.createdByThisStart(ctx, "container", name, rebuild)
		if found {
			err = errors.Join(err, e.removeReplay(ctx, rebuild, name))
		}
		return ReplayResult{}, stepErrorf("replay container", withUnanswered(err, unanswered))
	}
	res, err := replay(e.runnerIn(ctx, &Sandbox{AttemptID: rebuild, Container: name}), LandingRepo, head, oldBase, final)
	if rmErr := e.removeReplay(ctx, rebuild, name); rmErr != nil {
		return ReplayResult{}, errors.Join(err, rmErr)
	}
	return res, err
}

// removeReplay removes the replay container outside a context that may have ended, and checks that it is gone.
func (e *Engine) removeReplay(ctx context.Context, rebuild, name string) error {
	rctx, cancel := detached(ctx)
	defer cancel()
	if err := e.RemoveChecked(rctx, rebuild, "rm", "--force", name); err != nil {
		return stepErrorf("replay container", fmt.Errorf("removing %s: %w", name, err))
	}
	if left, err := e.existing(rctx, "container", name); err != nil || len(left) > 0 {
		return stepErrorf("replay container", fmt.Errorf("%s is left or unknown after its removal (%v)", name, err))
	}
	return nil
}
