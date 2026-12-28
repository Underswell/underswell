package executor

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"underswell/internal/vessel/wire"
)

// sdkRootKey is the job setting that selects the Darwin SDK passed to the helper.
const sdkRootKey = "SDKROOT"

// errUncertainStop is a Darwin step whose end could not be confirmed: the runner stops in place and
// keeps the slot.
var errUncertainStop = errors.New("darwin step stop not confirmed")

// darwinWaitBound bounds the helper command's wait after the job account was reaped.
const darwinWaitBound = 5 * time.Second

// DarwinStepCommand is the command that runs step s as the job account through the installed helper.
// The step's settings travel as one JSON argument: its cwd, PATH, LANG, execution id and one explicit
// environment of the job's variables with the step's own winning. The helper inherits no variable of
// the service.
//
// The SDK comes only from the job's SDKROOT setting: a step that sets SDKROOT is refused, a nonempty
// configured SDK must be absolute and reaches the helper as -sdkroot, and the key stays out of the
// JSON environment.
func (j Job) DarwinStepCommand(s wire.Step, resolved string) (*exec.Cmd, error) {
	pair, err := PairForRole(j.Role)
	if err != nil {
		return nil, err
	}
	if _, ok := s.Env[sdkRootKey]; ok {
		return nil, errors.New("step environment may not set " + sdkRootKey)
	}
	sdk := j.JobEnv[sdkRootKey]
	if sdk != "" && !filepath.IsAbs(sdk) {
		return nil, errors.New("configured " + sdkRootKey + " is not an absolute path")
	}
	settings, err := j.encodeDarwinStepSettings(s)
	if err != nil {
		return nil, err
	}
	args := darwinRunHelperArgs(pair.Job, j.Workspace, sdk)
	args = append(args, "-step", string(settings), "--", resolved)
	args = append(args, s.Argv[1:]...)
	cmd := exec.Command("/usr/bin/sudo", args...)
	cmd.Env = []string{}
	return cmd, nil
}

func darwinRunHelperArgs(job, workspace, sdk string) []string {
	args := []string{"-n", "-u", job, "--", "/usr/local/libexec/uw-vessel-job", "run",
		"-workspace", workspace}
	if sdk != "" {
		args = append(args, "-sdkroot", sdk)
	}
	return args
}

func (j Job) encodeDarwinStepSettings(s wire.Step) ([]byte, error) {
	env := make(map[string]string, len(j.JobEnv)+len(s.Env))
	maps.Copy(env, j.JobEnv)
	maps.Copy(env, s.Env)
	delete(env, sdkRootKey)
	return json.Marshal(map[string]any{"cwd": s.Cwd, "path": j.Path, "lang": j.Lang,
		"execution_id": j.ExecutionID, "env": env})
}

// endDarwinStep ends a running Darwin step: it reaps the job account through the helper, then waits
// for the helper command within darwinWaitBound. It returns the wait's error and whether the stop is
// confirmed.
func endDarwinStep(role string, grace time.Duration, done <-chan error) (error, bool) {
	cleaned := terminateJobAccount(role, grace)
	timer := time.NewTimer(darwinWaitBound)
	defer timer.Stop()
	select {
	case err := <-done:
		return err, cleaned
	case <-timer.C:
		return context.DeadlineExceeded, false
	}
}

func validAccountCensus(quiet bool, count int, err error) bool {
	return err == nil && count >= 0 && quiet == (count == 0)
}

func (Job) superviseAccount(probe func() (bool, int, error), round func(bool) error) bool {
	const maxRounds = 3
	for sent := 0; ; sent++ {
		quiet, count, err := probe()
		if !validAccountCensus(quiet, count, err) {
			return false
		}
		if quiet {
			return true
		}
		if sent == maxRounds || round(sent > 0) != nil {
			return false
		}
	}
}

func installedUID(name string) (uint32, bool) {
	account, err := user.Lookup(name)
	if err != nil {
		return 0, false
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	return uint32(uid), err == nil && uid != 0
}

// accountLookup resolves an installed account's UID; a check replaces it.
var accountLookup = installedUID

// serviceJobUID is the job account's UID for the role, only when this process is the role's service
// and both accounts are installed (resolvePair).
func serviceJobUID(role string) (uint32, bool) {
	_, job, err := resolvePair(role, accountLookup, os.Getuid(), os.Geteuid())
	return job, err == nil
}

func jobAccountEmpty(role string) bool {
	uid, ok := serviceJobUID(role)
	if !ok {
		return false
	}
	quiet, count, err := (Job{}).SystemAccountQuiescent(uid)
	return quiet && validAccountCensus(quiet, count, err)
}

func terminateJobAccount(role string, grace time.Duration) bool {
	uid, ok := serviceJobUID(role)
	if !ok {
		return false
	}
	pair, err := PairForRole(role)
	if err != nil {
		return false
	}
	job := Job{}
	return job.superviseAccount(func() (bool, int, error) {
		return job.SystemAccountQuiescent(uid)
	}, func(killOnly bool) error {
		if err := reapJobAccount(pair.Job, grace, killOnly); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
		return nil
	})
}

func reapJobAccount(job string, grace time.Duration, killOnly bool) error {
	args := []string{"-n", "-u", job, "--", "/usr/local/libexec/uw-vessel-job", "reap"}
	deadline := time.Now().Add(5 * time.Second)
	if killOnly {
		args = append(args, "-kill")
	} else {
		grace = max(grace, 0)
		args = append(args, "-grace", grace.String())
		deadline = deadline.Add(grace)
	}
	cmd := exec.Command("/usr/bin/sudo", args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return waitForJobAccountReaper(cmd, deadline)
}

func waitForJobAccountReaper(cmd *exec.Cmd, deadline time.Time) error {
	// Keep reaping the child even if the service's wait expires.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-timer.C:
		return context.DeadlineExceeded
	case err := <-done:
		if !time.Now().Before(deadline) {
			return context.DeadlineExceeded
		}
		if exit, ok := err.(*exec.ExitError); ok {
			status, ok := exit.Sys().(syscall.WaitStatus)
			if ok && status.Signaled() && status.Signal() == syscall.SIGKILL {
				return nil
			}
		}
		return err
	}
}
