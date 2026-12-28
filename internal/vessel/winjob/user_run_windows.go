package winjob

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// RunAsUser runs exe as the token user inside a fresh job and waits for it.
// The token and files are borrowed and never closed. A context done before
// creation starts nothing. Once the process is created, started stays true,
// the job is cleaned up before any handle closes, and a nonzero exit code is
// returned with a nil error.
func RunAsUser(ctx context.Context, token windows.Token, expectedSID, exe string, argv []string, dir string, env []string, stdout, stderr *os.File) (code uint32, started bool, err error) {
	return RunAsUserStarted(ctx, token, expectedSID, exe, argv, dir, env, stdout, stderr, nil)
}

// RunAsUserStarted is RunAsUser; a non-nil ready gets the pid and raw creation
// FILETIME once, before resume. Its error leaves the process never resumed.
func RunAsUserStarted(ctx context.Context, token windows.Token, expectedSID, exe string, argv []string, dir string, env []string, stdout, stderr *os.File, ready func(int, uint64) error) (code uint32, started bool, err error) {
	code, started, _, err = RunAsUserStartedConfirmed(ctx, token, expectedSID, exe, argv, dir, env, stdout, stderr, ready)
	return
}

// RunAsUserStartedConfirmed is RunAsUserStarted; confirmed is true when no
// process was created or job Cleanup reported zero active without error.
func RunAsUserStartedConfirmed(ctx context.Context, token windows.Token, expectedSID, exe string, argv []string, dir string, env []string, stdout, stderr *os.File, ready func(int, uint64) error) (code uint32, started, confirmed bool, err error) {
	confirmed = true
	if err = ctx.Err(); err != nil {
		return
	}
	job, err := Open()
	if err != nil {
		return
	}
	defer job.Close()
	pi, err := job.StartSuspendedAsUserIO(token, expectedSID, exe, argv, dir, env, stdout, stderr)
	if err != nil {
		return
	}
	started, confirmed = true, false
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	defer func() {
		active, cerr := job.Cleanup(5 * time.Second)
		confirmed = active == 0 && cerr == nil
		err = errors.Join(err, cerr)
	}()
	if err = ctx.Err(); err != nil {
		return
	}
	if ready != nil {
		var created uint64
		if created, err = userCreationTime(pi.Process); err != nil {
			return
		}
		if err = ready(int(pi.ProcessId), created); err != nil {
			return
		}
		if err = ctx.Err(); err != nil {
			return
		}
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		return
	}
	code, err = waitUserProcess(ctx, pi.Process)
	return
}
