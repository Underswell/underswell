package runner

import (
	"fmt"
	"path/filepath"
	"runtime"

	"underswell/internal/vessel/hostinfo"
	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// seal writes result.json once (the exact bytes the digest names) and moves the slot to
// result_sealed. Every result is sealed after a confirmed termination.
func (r *Runner) seal(x wire.Execution, checks []wire.InputCheck, steps []wire.StepResult, outcome, reason string) error {
	if err := r.closeExecutionWorkspace(x.ExecutionID); err != nil {
		return err
	}
	dir := r.Cfg.ExecDir(x.ExecutionID)
	res := wire.Result{Protocol: wire.Protocol, ExecutionID: x.ExecutionID, ClaimID: x.ClaimID, Inputs: checks,
		OS: runtime.GOOS, Arch: runtime.GOARCH, Kernel: hostinfo.Kernel(), RunnerVersion: r.Info.Version,
		BinarySHA256: r.Info.BinarySHA256, Tools: r.tools, Steps: steps, Outcome: outcome, Reason: reason,
		Termination: wire.Confirmed, Artifacts: manifest(x, filepath.Join(dir, "work"), steps), SealedAt: r.Now().UTC()}
	if err := res.Check(x); err != nil {
		return fmt.Errorf("runner: the result would not be accepted: %w", err)
	}
	b, err := wire.Encode(res)
	if err != nil {
		return err
	}
	if err := record.WriteAtomic(dir, "result.json", b, 0o600); err != nil {
		return err
	}
	r.st.Phase, r.st.ResultDigest = record.ResultSealed, wire.Sum(b)
	if err := r.save(); err != nil {
		return err
	}
	r.logf("sealed %s: %s %s, result %s", x.ExecutionID, outcome, reason, r.st.ResultDigest)
	r.hold("result_sealed")
	return nil
}

// allNotRun is every step of x as not run.
func allNotRun(x wire.Execution) []wire.StepResult {
	out := make([]wire.StepResult, len(x.Steps))
	for i := range out {
		out[i] = wire.StepResult{N: i + 1, NotRun: true}
	}
	return out
}
