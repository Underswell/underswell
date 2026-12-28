package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

const (
	depsManifest    = "package.json"
	depsManifestCap = 1 << 20
	depsLockCap     = 8 << 20
	depsListCap     = 4096
	depsGitTimeout  = time.Minute
)

// depsTree is the root of one commit as a dependency change reads it: the two files and their git blob ids.
type depsTree struct {
	Files                  DepsFiles
	ManifestBlob, LockBlob string
}

// depsGitEnv is the fixed environment of every git read of the agent's worktree: no configuration of the user or the system, no
// replace refs, no lazy fetch and no transport (the agent can write the repository's own configuration and refs).
func depsGitEnv() []string {
	return append(product.Env(), "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
}

// depsGitArgv is the command line of one git read: the fixed ten words, then the read's own.
func depsGitArgv(args ...string) []string {
	return append([]string{"git", "--no-pager", "--no-replace-objects", "--literal-pathspecs", "-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never"}, args...)
}

// depsGit runs one git read in the sandbox through the bounded exec path. The closed list of answers: exit 0 with the whole output and
// nothing on stderr is a read; a read cut at the cap (the bounded writer keeps the cap and counts the rest) is a refusal; a failed
// start, a timeout, a cancelled run, a failed exit, any stderr and a length the bounded writer cannot produce are errors.
func (e *Engine) depsGit(ctx context.Context, a *attempt, cap int, args ...string) ([]byte, error) {
	res, err := e.cfg.Sandboxes.ExecBounded(ctx, a.sb, sandbox.ExecSpec{Argv: depsGitArgv(args...), Env: depsGitEnv(), Timeout: depsGitTimeout, Cap: cap})
	switch {
	case err != nil:
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	case res.TimedOut:
		a.killed = true // the exec path does not say it killed the container: nothing is inspected
		return nil, fmt.Errorf("git %s timed out", args[0])
	case ctx.Err() != nil:
		return nil, fmt.Errorf("git %s: %w", args[0], ctx.Err())
	case res.ExitCode != 0:
		return nil, fmt.Errorf("git %s: exit code %d: %s", args[0], res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	case len(res.Stderr) != 0 || res.StderrTotal != 0:
		return nil, fmt.Errorf("git %s: exit code 0 with %d bytes on stderr", args[0], max(len(res.Stderr), int(res.StderrTotal)))
	case int64(len(res.Stdout)) != min(res.StdoutTotal, int64(cap)):
		return nil, fmt.Errorf("git %s: the output has %d bytes, %d were reported", args[0], len(res.Stdout), res.StdoutTotal)
	case res.StdoutTotal > int64(cap):
		return nil, &DepsRefusal{"too-large", "git " + args[0] + " wrote more than " + fmt.Sprint(cap) + " bytes"}
	}
	return res.Stdout, nil
}
