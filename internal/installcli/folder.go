package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// readFolder reads what project add registers from the folder: it must be the top folder of a
// Git work tree with a branch checked out, and the branch must hold a commit. It changes nothing
// in the folder. open is the door of an open project, which takes submodules too.
func readFolder(ctx context.Context, r Runner, folder string, open bool) (ref, commit string, err error) {
	inFolder := append([]string{"-C", folder}, gitPrefix...)
	res, err := r.Run(ctx, git(append(inFolder, "rev-parse", "--is-inside-work-tree", "--show-prefix")...))
	if err != nil {
		return "", "", fmt.Errorf("git could not be run: %w", err)
	}
	inside, prefix, _ := strings.Cut(strings.TrimSpace(res.Stdout), newline)
	if res.Exit != 0 || inside != "true" {
		return "", "", typedRefusal("not_work_tree", fmt.Errorf("%s is not a Git work tree: give the folder of an existing repository", folder))
	}
	if prefix != "" {
		return "", "", typedRefusal("not_top_folder", fmt.Errorf("%s is inside a work tree, not its top folder: give the repository's top folder", folder))
	}
	res, err = r.Run(ctx, git(append(inFolder, "symbolic-ref", "-q", "HEAD")...))
	if err != nil {
		return "", "", err
	}
	ref = strings.TrimSpace(res.Stdout)
	if res.Exit != 0 || !strings.HasPrefix(ref, "refs/heads/") {
		return "", "", typedRefusal("no_branch", fmt.Errorf("%s has no branch checked out: check out the branch to register", folder))
	}
	if !refPattern.MatchString(ref) {
		return "", "", typedRefusal("branch_refused", fmt.Errorf("the branch %s has a character this build does not register", ref))
	}
	if res, err = r.Run(ctx, git("check-ref-format", ref)); err != nil || res.Exit != 0 {
		invalid := fmt.Errorf("%s is not a valid branch name", ref)
		if err != nil {
			return "", "", invalid
		}
		return "", "", typedRefusal("branch_refused", invalid)
	}
	p := recipe{project: Registration{Folder: folder, Ref: ref}}
	res, err = r.Run(ctx, p.commit())
	if err != nil {
		return "", "", err
	}
	commit = strings.TrimSpace(res.Stdout)
	if res.Exit != 0 || !commitPattern.MatchString(commit) {
		return "", "", typedRefusal("no_commit", errors.New(folder+" has no commit at "+ref+": make the first commit, then register"))
	}
	if err := checkTracked(ctx, r, folder, commit, open); err != nil {
		return "", "", fmt.Errorf("%w, and run underswell project add again; nothing was registered", err)
	}
	return ref, commit, nil
}
