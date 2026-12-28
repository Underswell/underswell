package sandbox

import (
	"errors"
	"fmt"
)

// The lock-commit helper [isolation]: a one-shot hardened git container with exactly two mounts, the worktree and the
// lock source (read-only). No project code runs, and git has no transport and no lazy fetch.

const (
	// LockDir is where the lock source volume is mounted, read-only.
	LockDir = "/lock"
	// LockFile is the one file the helper reads there and writes at the worktree root.
	LockFile = "package-lock.json"
	// LockSourcePath is the lock inside the helper.
	LockSourcePath = LockDir + "/" + LockFile
)

// LockCommitContainer is the name of the lock-commit container of an attempt.
func LockCommitContainer(attempt string) string { return "uw-" + attempt + "-lockcommit" }

// LockCommitArgs are the arguments of the lock-commit container of attempt with no extra environment (image: the helper
// image, lockVolume: the lock source).
func LockCommitArgs(attempt, lockVolume, image string, check MountChecker) ([]string, error) {
	return lockCommitArgv(attempt, lockVolume, image, nil, check)
}

// lockCommitArgv are the arguments of the lock-commit container of attempt (image: the helper image, lockVolume: the lock source,
// env: the extra environment checkLockEnv allows).
func lockCommitArgv(attempt, lockVolume, image string, env []string, check MountChecker) ([]string, error) {
	if err := checkLockEnv(env); err != nil {
		return nil, err
	}
	if !attemptIDPattern.MatchString(attempt) {
		return nil, fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", attempt)
	}
	if image == "" {
		return nil, errors.New("helper image is empty")
	}
	own := NewSpec(attempt, image)
	if lockVolume == own.WorkVolume || lockVolume == own.SockVolume {
		return nil, fmt.Errorf("the lock source %s is a volume of attempt %s itself", lockVolume, attempt)
	}
	for _, m := range []Mount{
		{Source: lockVolume, Target: LockDir, Volume: true, ReadOnly: true},
		{Source: own.WorkVolume, Target: WorkDir, Volume: true},
	} {
		if err := check.Check(m); err != nil {
			return nil, err
		}
	}
	return join(
		[]string{"run", "--detach", "--name=" + LockCommitContainer(attempt)},
		hardening(attempt),
		gitContainer("lockcommit", WorkDir),
		append([]string{"--env=GIT_ALLOW_PROTOCOL=", "--env=GIT_NO_LAZY_FETCH=1"}, lockEnvFlags(env)...),
		[]string{"--volume=" + lockVolume + ":" + LockDir + ":ro", "--volume=" + own.WorkVolume + ":" + WorkDir},
		[]string{"--entrypoint=sleep", image, "infinity"},
	), nil
}
