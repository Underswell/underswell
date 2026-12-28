//go:build !windows

package executor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"underswell/internal/vessel/wire"
)

// runStep runs step n (1-based) and returns its result, whether it was stopped and whether its
// process started. On Darwin the step runs as the job account through the installed helper; a
// preparation error fails before any launch, and a stop that cannot be confirmed is an error.
func runStep(j Job, n int, s wire.Step, deadline time.Time, stdout, stderr *os.File) (wire.StepResult, stop, bool, error) {
	res := wire.StepResult{N: n}
	dir := filepath.Join(j.Workspace, s.Cwd)
	bin, err := Resolve(s.Argv[0], dir, j.Path)
	if err != nil {
		res.Error = wire.ErrorToolMissing
		return res, none, false, nil
	}
	cmd, err := j.stepCommand(s, bin, dir)
	if err != nil {
		res.Error = fmt.Sprintf("prepare: %v", err)
		return res, none, false, err
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := j.Hooks.launch(n); err != nil {
		return res, none, false, err
	}
	began := time.Now()
	if err := cmd.Start(); err != nil {
		res.Error = fmt.Sprintf("start: %v", err)
		return res, none, false, j.Hooks.done(n, nil, 0)
	}
	pid := cmd.Process.Pid
	done := make(chan error, 1)
	reaped := make(chan struct{})
	go reaper(pid, reaped)
	go func() { done <- cmd.Wait() }()
	if err := j.Hooks.started(n, pid, StartTime(pid)); err != nil {
		_, stopErr := j.stopStep(pid, done)
		close(reaped)
		return res, none, true, errors.Join(err, stopErr)
	}
	why := none
	select {
	case err = <-done:
	case <-j.Cancel:
		why = cancelled
	case <-time.After(time.Until(deadline)):
		why = timedOut
	}
	if why != none {
		var stopErr error
		if err, stopErr = j.stopStep(pid, done); stopErr != nil {
			close(reaped)
			res.DurationMillis = time.Since(began).Milliseconds()
			res.Error = stopErr.Error()
			return res, why, true, stopErr
		}
	}
	close(reaped)
	res.DurationMillis = time.Since(began).Milliseconds()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		code := 0
		res.Exit = &code
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		code := exitErr.ExitCode()
		res.Exit = &code
	default:
		res.Error = err.Error()
	}
	return res, why, true, j.Hooks.done(n, res.Exit, res.DurationMillis)
}

// stepOnDarwin selects the Darwin launch of a step; a check replaces it.
var stepOnDarwin = runtime.GOOS == "darwin"

// stepCommand is the step's command: the helper on Darwin, else the resolved binary in its own
// process group with the built environment. On Darwin the process must be the role's installed
// service (resolvePair) before any command is built, so no step is launched by another identity.
func (j Job) stepCommand(s wire.Step, bin, dir string) (*exec.Cmd, error) {
	if stepOnDarwin {
		if _, _, err := resolvePair(j.Role, accountLookup, os.Getuid(), os.Geteuid()); err != nil {
			return nil, err
		}
		return j.DarwinStepCommand(s, bin)
	}
	return &exec.Cmd{Path: bin, Args: s.Argv, Dir: dir,
		Env:         Env(j.Path, j.Lang, j.Home, j.Tmp, j.ExecutionID, j.JobEnv, s.Env),
		SysProcAttr: &syscall.SysProcAttr{Setpgid: true}}, nil
}

// stopStep ends a running step and returns its wait's error and, on Darwin, errUncertainStop when
// the account cleanup or the bounded wait could not confirm the end.
func (j Job) stopStep(pid int, done <-chan error) (error, error) {
	if runtime.GOOS != "darwin" {
		return endStep(pid, j.Grace, done), nil
	}
	err, ok := endDarwinStep(j.Role, j.Grace, done)
	if !ok {
		return err, errUncertainStop
	}
	return err, nil
}

// endStep ends a step that is still running: SIGTERM to its group and every descendant, up to grace,
// then SIGKILL, and returns its wait's error. It reaps nothing itself, so its wait never races.
func endStep(pgid int, grace time.Duration, done <-chan error) error {
	signal(pgid, unix.SIGTERM)
	select {
	case err := <-done:
		return err
	case <-time.After(grace):
	}
	signal(pgid, unix.SIGKILL)
	return <-done
}
