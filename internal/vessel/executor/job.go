package executor

import (
	"time"

	"underswell/internal/vessel/wire"
)

// Hooks let the runner record each boundary durably before it is crossed: Launch before a step
// starts (launch_intent), Started with its pid and start time, Done with its exit and duration. A
// hook error stops the execution in place.
type Hooks struct {
	Launch  func(n int) error
	Started func(n, pid int, startTime uint64) error
	Done    func(n int, exit *int, millis int64) error
}

// Job is one execution as the executor runs it.
type Job struct {
	// Role selects the account pair of a Darwin step: empty is the general runner, RoleVerify the verify runner.
	Role              string
	ExecutionID       string
	Workspace, LogDir string
	Home, Tmp         string
	Path, Lang        string
	JobEnv            map[string]string
	Tools             []string
	Steps             []wire.Step
	LogBytes          int64
	Timeout, Grace    time.Duration
	CgroupProcs       string
	Cancel            <-chan struct{}
	Hooks             Hooks
	// ProcessCleanup, when set, performs a bounded native cleanup of the job's processes and
	// returns how many remain active. Termination is confirmed only on a nil error and zero active.
	// When nil, Run falls back to Terminate.
	ProcessCleanup func() (uint32, error)

	// WindowsJobSID and WindowsJobCredentialFile are the nonsecret SID and credential path
	// of the installed Windows job account. The runner copies them from configuration,
	// where omitted values are empty. Job composition leaves the file untouched.
	WindowsJobSID, WindowsJobCredentialFile string

	// stepConfirmed is set by the Windows stepReady for one Run: it starts true and each
	// Windows step ANDs in the SDK cleanup confirmation. The wrapped ProcessCleanup reads it.
	stepConfirmed *bool
}

// Report is what happened: one entry per step, the outcome and reason, whether any step process
// started, and whether the termination was confirmed.
type Report struct {
	Steps           []wire.StepResult
	Outcome, Reason string
	Started         bool
	Confirmed       bool
}

func (h Hooks) launch(n int) error {
	if h.Launch == nil {
		return nil
	}
	return h.Launch(n)
}

func (h Hooks) started(n, pid int, st uint64) error {
	if h.Started == nil {
		return nil
	}
	return h.Started(n, pid, st)
}

func (h Hooks) done(n int, exit *int, ms int64) error {
	if h.Done == nil {
		return nil
	}
	return h.Done(n, exit, ms)
}
