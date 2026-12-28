package deliver

import (
	"path/filepath"
	"strings"
)

// held says why a branch that is not HEAD here must still not be moved: worktree when another
// work tree of the folder has it checked out, rebase when a rebase or a bisect is under way
// (it holds a branch while HEAD is detached). Empty when nothing holds the branch.
func (d driver) held(ref string) (string, error) {
	list, err := step(d.folder, "list the work trees", "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	if strings.Contains(list.out+newline, "branch "+ref+newline) {
		return "worktree", nil
	}
	dotGit := filepath.Join(d.ps.Folder, ".git")
	for _, name := range []string{"rebase-merge", "rebase-apply", "BISECT_LOG"} {
		for _, pattern := range []string{filepath.Join(dotGit, name), filepath.Join(dotGit, "worktrees", "*", name)} {
			if found, _ := filepath.Glob(pattern); len(found) > 0 {
				return "rebase", nil
			}
		}
	}
	return "", nil
}

// move fast-forwards a branch that is not checked out: the ref alone, by update-ref with its old
// commit checked. The caller has shown that tip is strictly ahead of cur. No file and no index is
// touched.
func (d driver) move(ref, tip, cur string) (Result, error) {
	res := Result{Commit: tip}
	why, err := d.held(ref)
	if err != nil || why != "" {
		res.State, res.Detail = Elsewhere, why
		return res, err
	}
	if _, err := step(d.folder, "move the branch", "update-ref", "-m", "underswell: fast-forward to "+tip, ref, tip, cur); err != nil {
		return res, err
	}
	res.State, res.Detail = Moved, cur
	return res, nil
}
