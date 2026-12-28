package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// statusArgs list everything that makes a worktree differ from its HEAD: edits,
// staged edits, deletions, untracked files and ignored files.
var statusArgs = []string{"status", "--porcelain", "--untracked-files=all", "--ignored"}

// flagsArgs list the index entries with their flags. `git status` does not report a
// change to a file whose entry is marked assume-unchanged or skip-worktree (lower-case
// or non-H tags), and the index is copied with the project, so such an entry could
// carry different bytes under the base commit's digest.
var flagsArgs = []string{"ls-files", "-v"}

// flaggedEntries returns the lines of `git ls-files -v` that are not plain tracked
// entries (tag H).
func flaggedEntries(lsFiles string) string {
	var flagged []string
	for _, line := range strings.Split(lsFiles, "\n") {
		if line != "" && !strings.HasPrefix(line, "H ") {
			flagged = append(flagged, line)
		}
	}
	return strings.Join(flagged, "\n")
}

// checkProject refuses a project directory whose content is not exactly the base
// commit. The worktree of an attempt is a copy of that directory, so a copy of anything
// else would be attributed to the base commit's digest (data-flow contract, row 7).
func checkProject(dir, base string) error {
	head, err := hostGit(dir, "rev-parse", "HEAD")
	if err != nil {
		return fmt.Errorf("project %s: %w", dir, err)
	}
	if head != base {
		return fmt.Errorf("project %s is at %s, not at the recorded base commit %s", dir, head, base)
	}
	flags, err := hostGit(dir, flagsArgs...)
	if err != nil {
		return fmt.Errorf("project %s: %w", dir, err)
	}
	if flagged := flaggedEntries(flags); flagged != "" {
		return fmt.Errorf("project %s has index entries that hide changes from git status:\n%s", dir, flagged)
	}
	status, err := freshIndexStatus(dir, base)
	if err != nil {
		return fmt.Errorf("project %s: %w", dir, err)
	}
	if status != "" {
		return fmt.Errorf("project %s differs from its base commit %s:\n%s", dir, base, status)
	}
	return nil
}

// readTreeArgs rebuild an index from a commit's tree. The new entries carry no stat data,
// so a status that follows must read every file's bytes; an index that git has already
// refreshed trusts the size and mtime it recorded, and a same-size edit with a restored
// mtime hides behind them (core.trustctime=false, core.checkstat=minimal).
func readTreeArgs(base string) []string { return []string{"read-tree", base} }

// freshIndexStatus is `git status` of dir against base using a throwaway index built from
// base's tree, so the verdict rests on the bytes of the files and not on the stat cache
// that travels in dir's own index. The caller's checkout is not touched.
func freshIndexStatus(dir, base string) (string, error) {
	scratch, err := os.MkdirTemp("", "uw-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(scratch, "index")}
	if _, err := hostGitEnv(dir, env, readTreeArgs(base)...); err != nil {
		return "", err
	}
	return hostGitEnv(dir, env, statusArgs...)
}

// hostGit runs git on the host with nothing of the user's configuration and nothing the
// repository could make it execute.
func hostGit(dir string, args ...string) (string, error) { return hostGitEnv(dir, nil, args...) }

// hostGitEnv is hostGit with extra environment variables.
func hostGitEnv(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
