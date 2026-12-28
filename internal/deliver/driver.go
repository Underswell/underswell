package deliver

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

var commitPattern = regexp.MustCompile("^[0-9a-f]{40}$")

// driver is one delivery: the volume's repository, only read, and the folder's.
type driver struct {
	ps     Paths
	source repo
	folder repo
}

func newDriver(ctx context.Context, ps Paths, env []string) driver {
	// The volume is read with the recipe's whole prefix. The folder keeps its own reflog
	// setting, so a fast-forward stays in the branch's reflog, and never recurses into
	// submodules.
	source := append(append([]string{}, hardened...), "-c", "core.logAllRefUpdates=false", "--git-dir="+ps.Source)
	folder := append(append([]string{}, hardened...), "-c", "submodule.recurse=false", "--git-dir="+ps.Folder+"/.git", "--work-tree="+ps.Folder)
	return driver{ps: ps,
		source: repo{ctx: ctx, git: ps.Git, env: env, dir: ps.Tmp, args: source},
		folder: repo{ctx: ctx, git: ps.Git, env: env, dir: ps.Folder, args: folder}}
}

// step runs one Git command that must exit 0 and names the step when it does not.
func step(r repo, what string, args ...string) (answer, error) {
	a, err := r.run("", args...)
	if err != nil {
		return a, fmt.Errorf("%s: git could not be run: %w", what, err)
	}
	if a.exit != 0 {
		return a, fmt.Errorf("%s: git exited %d: %s", what, a.exit, a.said)
	}
	return a, nil
}

// commitAt reads the commit a ref of r names: empty when the ref does not exist.
func commitAt(r repo, what, ref string) (string, error) {
	a, err := r.run("", "show-ref", "--verify", "--hash", ref)
	switch {
	case err != nil:
		return "", fmt.Errorf("%s: git could not be run: %w", what, err)
	case a.exit != 0 && a.out == "":
		return "", nil
	case a.exit != 0 || !commitPattern.MatchString(a.out):
		return "", errors.New(what + ": " + ref + " does not name a commit")
	}
	return a.out, nil
}

// has reports whether r holds the commit.
func has(r repo, commit string) bool {
	a, err := r.run("", "cat-file", "-e", commit+"^{commit}")
	return err == nil && a.exit == 0
}
