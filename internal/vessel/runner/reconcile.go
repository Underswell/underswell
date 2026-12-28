package runner

import (
	"context"
	"os"
	"path/filepath"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// reconcile applies the restart table of section 2.8 before any discovery; it never relaunches a
// step. A disagreement (i) or (ii) stops discovery.
func (r *Runner) reconcile(ctx context.Context, h wire.HelloReply) error {
	out := h.Outstanding
	switch r.st.Phase {
	case "":
		if out != nil {
			return r.block("disagreement (ii): the server shows execution " + out.ExecutionID + " outstanding and the slot is empty")
		}
		return nil
	case record.ClaimIntent:
		if out != nil && out.ClaimID != r.st.ClaimID {
			return r.block("disagreement (ii): the server shows execution " + out.ExecutionID + " with another claim id")
		}
		return nil
	case record.Delivered:
		return r.release()
	}
	x, err := r.loadExecution()
	if err != nil {
		return err
	}
	r.logf("recovering %s at %s", x.ExecutionID, r.st.Phase)
	switch r.st.Phase {
	case record.Assigned, record.LaunchIntent, record.Started:
		if r.st.Phase == record.Assigned && (out == nil || out.ExecutionID != x.ExecutionID || out.ClaimID != r.st.ClaimID) {
			return r.block("disagreement (i): execution " + x.ExecutionID + " is not outstanding for this runner on the server")
		}
		if (r.st.StepRunning() || r.st.TerminationUnconfirmed) && !r.jobAccountConfirmed() {
			r.st.TerminationUnconfirmed = true
			return r.block("termination_unconfirmed after a restart; stop the service, then resolve")
		}
		recovered, err := r.recoverResult(x)
		if err != nil {
			return err
		}
		if !recovered {
			if r.st.Phase == record.Assigned {
				r.st.TerminationUnconfirmed = false
				return r.runAssigned(ctx, x)
			}
			if err := r.sealInterrupted(x); err != nil {
				return err
			}
		}
	}
	return r.deliver(ctx, x)
}

// loadExecution reads the stored spec of the slot's execution and checks it against the record.
func (r *Runner) loadExecution() (wire.Execution, error) {
	var x wire.Execution
	b, err := os.ReadFile(filepath.Join(r.Cfg.ExecDir(r.st.ExecutionID), "execution.json"))
	if err != nil || wire.Sum(b) != r.st.SpecDigest {
		return x, record.ErrCorrupt
	}
	return x, wire.Decode(b, &x)
}
