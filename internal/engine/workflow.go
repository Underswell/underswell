package engine

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/position"
)

// workflow runs the task's phases, one attempt each, under the engine lock. Before each phase it
// derives the task's position from its settled attempts and their verdicts: there is no cursor. The
// first phase is first when it is given, already opened (Submit); otherwise Run's task must have a
// next step, or it is refused with ErrNotRunnable. A successor starts from its predecessor's
// transfer, bound to that predecessor's verdict. The workflow stops when no step may start
// (complete, failed, or waiting for a verdict) or when the caller's context has ended; a complete
// or failed workflow destroys its transfers. It returns the Outcome of the last phase it ran.
func (e *Engine) workflow(ctx context.Context, task Task, first *attempt) (Outcome, error) {
	var out Outcome
	for ran := 0; ; ran++ {
		a := first
		first = nil
		if a == nil {
			if ran > 0 && ctx.Err() != nil {
				return out, nil // interrupted after this phase: only an explicit run continues it (68a-3, 110)
			}
			pos, phases, steps, err := e.taskPosition(ctx, task)
			if err != nil {
				return out, err
			}
			if ran > 0 && pos.Next != 0 && pos.Next != out.Step+1 {
				return out, fmt.Errorf("engine: task %s: after step %d the next step is %d", task.ID, out.Step, pos.Next)
			}
			if pos.Next == 0 {
				if ran == 0 {
					return out, fmt.Errorf("engine: task %s is %s after %d steps (%s): %w", task.ID, pos.State, pos.Done, pos.Reason, ErrNotRunnable)
				}
				e.endWorkflow(ctx, steps, pos, phases, &out)
				return out, nil
			}
			if a, err = e.openPhase(ctx, task, pos, phases); err != nil {
				return out, err
			}
		}
		var err error
		if out, err = e.runOpened(ctx, a); err != nil {
			return out, err
		}
	}
}

// position derives the task's position from its settled phases. A history that no workflow
// produces, or one that cannot be read, is an error.
func (e *Engine) position(ctx context.Context, taskID string, steps int) (position.Position, []position.Phase, error) {
	phases, err := e.cfg.VerdictReads.Phases(ctx, taskID)
	if err != nil {
		return position.Position{}, nil, fmt.Errorf("engine: read the phases of task %s: %w", taskID, err)
	}
	pos, err := position.Derive(steps, phases)
	if err != nil {
		return position.Position{}, nil, fmt.Errorf("engine: task %s: %w", taskID, err)
	}
	return pos, phases, nil
}

// openPhase opens the one attempt of the task's next step. A successor phase takes its source from
// its predecessor's transfer, at the predecessor's final commit, and is bound to the snapshot
// digest of the predecessor's verdict (open, then populate and bind).
func (e *Engine) openPhase(ctx context.Context, task Task, pos position.Position, phases []position.Phase) (*attempt, error) {
	p, static, err := e.phaseProduct(ctx, task, pos.Next, phases)
	if err != nil {
		return nil, err
	}
	id, err := e.openAttempt(ctx, task.ID, task.slot, p, pos.Next)
	if err != nil {
		return nil, fmt.Errorf("engine: start attempt: %w", err)
	}
	a := &attempt{id: id, task: task, step: pos.Next, prod: p, static: static}
	if pos.Next > 1 {
		pred := phases[pos.Next-2]
		a.task.ProjectDir, a.task.ProjectVolume, a.task.TargetRef = "", "", ""
		a.task.BaseCommit, a.from, a.bind = pred.FinalCommit, pred.AttemptID, pred.SnapshotDigest
	}
	return a, nil
}

// endWorkflow destroys the transfers of a workflow that is complete or failed (addendum cases 1
// and 5), through the one cleanup tool. A one-step workflow has none (69 condition b), and a
// workflow that waits for a verdict keeps them (case 2). Every phase but the last is asked,
// whatever its status: a phase errored after its transfer was made (by its teardown, say) still
// has one, and destroying a transfer that was never made removes nothing.
func (e *Engine) endWorkflow(ctx context.Context, steps int, pos position.Position, phases []position.Phase, out *Outcome) {
	if steps < 2 || (pos.State != position.Complete && pos.State != position.Failed) {
		return
	}
	dctx, cancel := detached(ctx)
	defer cancel()
	var failed []string
	for _, p := range phases {
		if p.Ordinal >= steps {
			continue
		}
		if err := e.cfg.Sandboxes.DestroyTransfer(dctx, p.AttemptID); err != nil {
			failed = append(failed, fmt.Sprintf("the transfer of attempt %s: %v", p.AttemptID, err))
		}
	}
	if len(failed) > 0 {
		out.TransferProblem = strings.Join(failed, "; ")
		e.logf("workflow (actor: engine): %s", out.TransferProblem)
	}
}

// taskPosition is the task's position against its own product's steps.
func (e *Engine) taskPosition(ctx context.Context, t Task) (position.Position, []position.Phase, int, error) {
	p, err := e.productOf(t)
	if err != nil {
		return position.Position{}, nil, 0, err
	}
	pos, phases, err := e.position(ctx, t.ID, len(p.Workflow))
	return pos, phases, len(p.Workflow), err
}
