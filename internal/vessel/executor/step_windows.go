package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"underswell/internal/vessel/winjob"
	"underswell/internal/vessel/wire"
)

var errCleanupUnconfirmed = errors.New("executor: Windows job cleanup unconfirmed")

// stepReady logs the configured job account on and closes the token at once, before tools,
// files, hooks or cleanup. It then grants the job access to the workspace and wraps ProcessCleanup: the prior callback always runs and
// keeps its count and error; an unconfirmed SDK cleanup turns a nil error into an error.
func stepReady(j *Job) error {
	if j.WindowsJobSID == "" || j.WindowsJobCredentialFile == "" {
		return ErrStepIdentityUnavailable
	}
	tok, err := winjob.ReadJobToken(j.WindowsJobCredentialFile, j.WindowsJobSID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStepIdentityUnavailable, err)
	}
	tok.Close()
	if err := prepareWindowsWorkspace(j.Workspace, j.WindowsJobSID); err != nil {
		return err
	}
	flag, prior := new(bool), j.ProcessCleanup
	*flag = true
	j.stepConfirmed = flag
	j.ProcessCleanup = func() (uint32, error) {
		var active uint32
		var err error
		if prior != nil {
			active, err = prior()
		}
		if !*flag {
			err = errors.Join(err, errCleanupUnconfirmed)
		}
		return active, err
	}
	return nil
}

func runStep(j Job, n int, s wire.Step, deadline time.Time, stdout, stderr *os.File) (wire.StepResult, stop, bool, error) {
	return runWindowsJobStep(j, n, s, deadline, stdout, stderr)
}

// runWindowsJobStep runs step n as the job account in a fresh job object. Launch is recorded
// before creation and Started before resume; a Started error leaves the process never resumed
// and skips Done. Cancel and the deadline end the job through the SDK cleanup.
func runWindowsJobStep(j Job, n int, s wire.Step, deadline time.Time, stdout, stderr *os.File) (wire.StepResult, stop, bool, error) {
	res := wire.StepResult{N: n}
	dir := filepath.Join(j.Workspace, s.Cwd)
	bin, err := Resolve(s.Argv[0], dir, j.Path)
	if err != nil {
		res.Error = wire.ErrorToolMissing
		return res, none, false, nil
	}
	if j.stepConfirmed == nil {
		return res, none, false, ErrStepIdentityUnavailable
	}
	tok, err := winjob.ReadJobToken(j.WindowsJobCredentialFile, j.WindowsJobSID)
	if err != nil {
		return res, none, false, fmt.Errorf("%w: %v", ErrStepIdentityUnavailable, err)
	}
	defer tok.Close()
	if err := j.Hooks.launch(n); err != nil {
		return res, none, false, err
	}
	ctx, end := stepContext(j.Cancel, deadline)
	defer end()
	var hookErr error
	ready := func(pid int, st uint64) error {
		hookErr = j.Hooks.started(n, pid, st)
		return hookErr
	}
	env := Env(j.Path, j.Lang, j.Home, j.Tmp, j.ExecutionID, j.JobEnv, s.Env)
	began := time.Now()
	code, started, confirmed, err := winjob.RunAsUserStartedConfirmed(ctx, tok, j.WindowsJobSID, bin, s.Argv, dir, env, stdout, stderr, ready)
	*j.stepConfirmed = *j.stepConfirmed && confirmed
	if hookErr != nil {
		return res, none, true, err
	}
	why := none
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		why = timedOut
	case errors.Is(err, context.Canceled):
		why = cancelled
	}
	if started {
		res.DurationMillis = time.Since(began).Milliseconds()
	}
	switch {
	case err == nil:
		c := int(code)
		res.Exit = &c
	case !started && why == none:
		res.Error = fmt.Sprintf("start: %v", err)
	default:
		res.Error = err.Error()
	}
	return res, why, started, j.Hooks.done(n, res.Exit, res.DurationMillis)
}
