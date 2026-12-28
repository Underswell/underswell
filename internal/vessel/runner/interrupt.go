package runner

import (
	"path/filepath"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/wire"
)

// interruptedSteps rebuilds the steps of an execution that was interrupted from the record: a done
// step keeps its recorded exit, the step that was running has no exit (never invented), later steps
// are not run; each keeps the logs found on disk.
func (r *Runner) interruptedSteps(x wire.Execution) []wire.StepResult {
	dir := r.Cfg.ExecDir(x.ExecutionID)
	logs := filepath.Join(dir, "logs")
	out := allNotRun(x)
	for _, e := range r.st.Steps {
		if e.N < 1 || e.N > len(out) || !e.Launched {
			continue
		}
		s := wire.StepResult{N: e.N, Exit: e.Exit, DurationMillis: e.DurationMillis}
		if !e.Done {
			s.Error = "interrupted"
		}
		stdout := executor.LogPath(logs, e.N, "stdout")
		if a := x.Steps[e.N-1].StdoutArtifact; a != "" {
			stdout = filepath.Join(dir, "work", a)
		}
		s.Stdout = executor.Head(stdout, x.Limits.LogBytes)
		s.Stderr = executor.Head(executor.LogPath(logs, e.N, "stderr"), x.Limits.LogBytes)
		out[e.N-1] = s
	}
	return out
}

// sealInterrupted seals interrupted, incomplete after a confirmed termination with no relaunch.
func (r *Runner) sealInterrupted(x wire.Execution) error {
	r.st.TerminationUnconfirmed, r.st.Blocked = false, ""
	return r.seal(x, nil, r.interruptedSteps(x), wire.Interrupted, wire.ReasonIncomplete)
}
