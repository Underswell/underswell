package executor

import (
	"errors"
	"os"
	"runtime"
	"time"

	"underswell/internal/vessel/wire"
)

// ErrStepIdentityUnavailable is returned when the platform cannot launch steps under their
// dedicated step identity; Run then crosses no boundary at all.
var ErrStepIdentityUnavailable = errors.New("executor: dedicated step identity unavailable")

// stop says why a step was ended before it exited by itself.
type stop int

const (
	none stop = iota
	cancelled
	timedOut
)

// Run runs the job's steps in order and stops at the first nonzero exit: later steps are not_run. A
// required tool missing before step 1 is not_executed; a command not found at its step is that step's
// tool_missing. After every outcome every process of the job is ended and the termination checked
// (Report.Confirmed). An error is a hook or file failure: the runner stops in place.
func Run(j Job) (Report, error) {
	if err := stepReady(&j); err != nil {
		return Report{}, err
	}
	r := Report{Outcome: wire.Completed, Confirmed: true}
	for _, t := range j.Tools {
		if _, err := Resolve(t, j.Workspace, j.Path); err != nil {
			r.Outcome, r.Reason = wire.NotExecuted, wire.ReasonToolMissing
			r.Steps = notRun(j.Steps, 0)
			r.Steps[0].Error = wire.ErrorToolMissing + ": " + t
			r.Steps[0].NotRun = false
			return r, nil
		}
	}
	if err := j.PrepareStepDirectories(runtime.GOOS == "darwin"); err != nil {
		return r, err
	}
	ws, err := os.OpenRoot(j.Workspace)
	if err != nil {
		return r, err
	}
	defer ws.Close()
	deadline := time.Now().Add(j.Timeout)
	for i, s := range j.Steps {
		res, why, started, err := j.step(ws, i+1, s, deadline)
		r.Steps = append(r.Steps, res)
		r.Started = r.Started || started
		if err != nil {
			r.Confirmed = j.confirmCleanup()
			return r, err
		}
		switch {
		case why == cancelled:
			r.Outcome = wire.Cancelled
		case why == timedOut:
			r.Outcome = wire.TimedOut
		case res.Error == wire.ErrorToolMissing && !r.Started:
			r.Outcome, r.Reason = wire.NotExecuted, wire.ReasonToolMissing
		case res.Error == "" && *res.Exit == 0:
			continue
		}
		r.Steps = append(r.Steps, notRun(j.Steps, i+1)...)
		break
	}
	r.Confirmed = j.confirmCleanup()
	return r, nil
}

// PrepareStepDirectories creates the directories the service owns before the first step. On Darwin
// that is the log directory alone: the installed job helper creates the private HOME, temporary
// and cache directories as uwjob. Elsewhere the log, home and tmp directories are created mode 0700.
func (j Job) PrepareStepDirectories(darwin bool) error {
	paths := []string{j.LogDir}
	if !darwin {
		paths = append(paths, j.Home, j.Tmp)
	}
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// terminateRole ends the job's processes for the runner role; a check replaces it.
var terminateRole = TerminateFor

func (j Job) confirmCleanup() bool {
	if j.ProcessCleanup == nil {
		return terminateRole(j.Role, 0, j.Grace, j.CgroupProcs)
	}
	active, err := j.ProcessCleanup()
	return err == nil && active == 0
}

func notRun(steps []wire.Step, from int) []wire.StepResult {
	var out []wire.StepResult
	for i := from; i < len(steps); i++ {
		out = append(out, wire.StepResult{N: i + 1, NotRun: true})
	}
	return out
}
