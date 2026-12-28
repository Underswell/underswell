package engine

import "context"

// DepsLockPorts are what a server gives the engine to regenerate the lock file of a dependency change (slice 5). The
// engine reaches the lock run and the lock-commit helper only through them, so it imports neither. One port left nil
// refuses a dependency task by name.
type DepsLockPorts struct {
	// Check judges the agent's change of its manifest against the base's: a *DepsRefusal for a change it refuses.
	Check func(before, after DepsFiles) error
	// Regenerate runs the one lock run on the agent's manifest and the old lock, and leaves the new lock in a volume. A volume named in the
	// answer is the engine's to Release, error or not; a run that fails before it holds a volume names none.
	Regenerate func(ctx context.Context, req LockRun) (LockRunResult, error)
	// Stop and Start stop and start one container by name: the agent's containers must be down while the helper writes.
	Stop, Start func(ctx context.Context, container string) error
	// Commit runs the lock-commit helper on the worktree of the attempt.
	Commit func(ctx context.Context, req LockCommitRequest) (LockCommitResult, error)
	// Release removes the volume that held the new lock.
	Release func(ctx context.Context, volume string) error
}

// DepsHelperEnv is the environment the helper must run with besides its own: no global git configuration.
const DepsHelperEnv = "GIT_CONFIG_GLOBAL=/dev/null"

// DepsFiles are the two files of the repository root as one commit has them: package.json, and package-lock.json when HasLock.
type DepsFiles struct {
	Manifest, Lock []byte
	HasLock        bool
}

// DepsRefusal is a judgment of a port or of the engine on a dependency change; any other error of a port is an infrastructure problem.
type DepsRefusal struct{ Code, Why string }

func (e *DepsRefusal) Error() string { return e.Code + ": " + e.Why }

// LockRun is the input of the lock run: the agent's manifest and the lock the base had.
type LockRun struct {
	Attempt        string
	Manifest, Lock []byte
	HasLock        bool
}

// LockRunResult is what the lock run made: the volume that holds package-lock.json, its sha256 and git blob id, the recipe and run ids.
type LockRunResult struct {
	Volume, SHA256, Blob, Recipe, RunID string
	Denied                              map[string]int
	Notices                             []string
}

// LockCommitRequest is the helper's input: the agent's final commit, the lock to commit on it, and the helper's environment.
type LockCommitRequest struct {
	Attempt, Volume, Head, SHA256, Blob string
	Env                                 []string
}

// LockCommitResult is the lock commit and its tree.
type LockCommitResult struct{ Commit, Tree string }

func (p DepsLockPorts) complete() bool {
	return p.Check != nil && p.Regenerate != nil && p.Stop != nil && p.Start != nil && p.Commit != nil && p.Release != nil
}
