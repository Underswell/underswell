package runner

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// accept takes an execution assigned with this runner's claim id: it stores its spec and moves the
// slot to assigned, then runs it.
func (r *Runner) accept(ctx context.Context, x wire.Execution) error {
	if err := x.Check(); err != nil {
		return r.block("the server assigned an execution this runner refuses: " + err.Error())
	}
	dir := r.Cfg.ExecDir(x.ExecutionID)
	b, err := wire.Encode(x)
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		err = record.WriteAtomic(dir, "execution.json", b, 0o600)
	}
	if err != nil {
		return err
	}
	r.st = record.State{Phase: record.Assigned, ClaimID: x.ClaimID, ExecutionID: x.ExecutionID, SpecDigest: wire.Sum(b)}
	if err := r.save(); err != nil {
		return err
	}
	r.logf("assigned %s (job %s)", x.ExecutionID, x.JobID)
	r.hold("assigned")
	return r.runAssigned(ctx, x)
}

// runAssigned prepares the job workspace, then checks the inputs, runs the steps with
// heartbeats, seals and delivers. New and resumed claims both pass through here.
func (r *Runner) runAssigned(ctx context.Context, x wire.Execution) error {
	return r.runAssignedWithWorkspace(ctx, x, r.prepareAssignedWorkspace)
}

// runAssignedWithWorkspace calls prepare before any input fetch. A refusal returns at
// once with the saved state untouched; any later error is joined with the closure of
// the execution workspace.
func (r *Runner) runAssignedWithWorkspace(ctx context.Context, x wire.Execution, prepare func(string) error) (err error) {
	if err := prepare(x.ExecutionID); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if cerr := r.closeExecutionWorkspace(x.ExecutionID); cerr != nil {
				err = errors.Join(err, cerr)
			}
		}
	}()
	checks, reason, err := r.fetchInputs(ctx, x, r.Cfg.ExecDir(x.ExecutionID))
	if err != nil {
		return err
	}
	if reason != "" {
		if err := r.seal(x, checks, allNotRun(x), wire.RejectedInput, reason); err != nil {
			return err
		}
		return r.deliver(ctx, x)
	}
	cancel, abandoned, once := make(chan struct{}), false, sync.Once{}
	var step atomic.Int32
	hctx, stopHeartbeats := context.WithCancel(ctx)
	go r.heartbeats(hctx, x, &step, func(ab bool) { once.Do(func() { abandoned = ab; close(cancel) }) })
	rep, err := executor.Run(r.job(x, cancel, &step))
	stopHeartbeats()
	if err != nil {
		return err
	}
	if !rep.Confirmed {
		r.st.TerminationUnconfirmed = true
		if err := r.save(); err != nil {
			return err
		}
		return r.block("termination_unconfirmed: processes of the job remain; stop the service, then resolve")
	}
	r.hold("steps_done")
	if once.Do(func() {}); abandoned && rep.Outcome == wire.Cancelled {
		rep.Reason = wire.Abandoned
	}
	if err := r.seal(x, checks, rep.Steps, rep.Outcome, rep.Reason); err != nil {
		return err
	}
	return r.deliver(ctx, x)
}
