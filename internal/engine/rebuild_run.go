package engine

import (
	"context"
	"strings"
)

// run runs an opened attempt: the agent's topology (execute), or a rebuild's replay.
func (e *Engine) run(ctx context.Context, a *attempt) {
	if a.task.rebuild == nil {
		e.execute(ctx, a)
		return
	}
	e.replay(ctx, a)
}

// replay is a rebuild attempt's run [isolation]: the sandbox at the new head, its observer pin, start tree and brief
// as for every attempt; then, in place of the selection, the network, the proxy, the identity and its follow, the
// source candidate's commits replayed onto the head in the replay container: no model, no session, no network. A
// clean replay is judged as a run's commit is: the final commit read, the product's tools run on it. A conflict
// fails the attempt with its paths; anything else errors it.
func (e *Engine) replay(ctx context.Context, a *attempt) {
	for _, step := range []struct {
		name string
		do   func(context.Context, *attempt) error
	}{
		{"sandbox", e.startSandbox}, {"observer pin", e.buildPin}, {"start tree", e.recordStartTree}, {"brief", e.recordBrief},
	} {
		if err := step.do(ctx, a); err != nil {
			a.problem("%s: %v", step.name, err)
			return
		}
	}
	src := a.task.rebuild
	if e.cfg.Rebuilds.Replays == nil {
		a.problem("replay: %v", ErrRebuildNotConfigured)
		return
	}
	res, err := e.cfg.Rebuilds.Replays.Replay(ctx, a.id, src.attempt, a.task.BaseCommit, src.oldBase, src.final)
	switch {
	case err != nil:
		a.problem("replay: %v", err)
		return
	case len(res.Conflicts) > 0:
		a.fail("%s%s", RebuildConflict, strings.Join(res.Conflicts, ", "))
		return
	}
	e.readCommit(ctx, a)
	if a.finalCommit != "" && a.finalCommit != res.Commit {
		a.problem("replay: the worktree is at %s, not at the replayed commit %s", a.finalCommit, res.Commit)
		a.finalCommit = ""
	}
	if a.finalCommit != "" {
		e.runTools(ctx, a)
	}
}
