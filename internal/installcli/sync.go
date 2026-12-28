package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// projectSync brings the commits the person made on the registered branch of the folder into the
// project volume: explicit, a strict fast-forward only. The folder is only read, by the host's Git;
// the objects enter the volume through index-pack --strict in the recipe's container, then the
// branch moves with its old commit checked. The engine never gets the folder. Sync refuses while an
// attempt container exists on the daemon. A task that is open with none is not seen: it keeps its
// base, and the engine refuses its landing because the branch is no longer there (recorded limit
// 17).
func projectSync(ctx context.Context, std IO, env Env) error {
	if err := env.Images.Check(); err != nil {
		return err
	}
	project, registered, err := LoadRegistration(env.StateDir)
	if err != nil {
		return err
	}
	if !registered {
		return errors.New("no project is registered: run underswell project add [NAME] FOLDER first")
	}
	if err := requireDaemon(ctx, env); err != nil {
		return err
	}
	unlock, err := holdProject(env.StateDir, project.Name)
	if err != nil {
		return err
	}
	defer unlock()
	p := recipe{project: project, image: env.Images.helperImage()}
	mine, err := commitOf(ctx, env.Runner, "read "+project.Ref+" in the folder", p.commit())
	if err != nil {
		return err
	}
	theirs, err := commitOf(ctx, env.Runner, "read the project volume", tipCmd(env.Images, project))
	if err != nil {
		return err
	}
	if err := strictlyAhead(ctx, env.Runner, p, theirs, mine); err != nil {
		return err
	}
	if err := checkTracked(ctx, env.Runner, project.Folder, mine, project.Open != ""); err != nil {
		return fmt.Errorf("%w, and run underswell project sync again; nothing was changed", err)
	}
	if project.Open != "" {
		if err := sameSubmodules(ctx, env.Runner, p, theirs, mine); err != nil {
			return err
		}
	}
	if err := noAttempt(ctx, env); err != nil {
		return err
	}
	note, err := importSaying(ctx, env, p, theirs, mine)
	if err != nil {
		return err
	}
	if _, err := must(ctx, env.Runner, "move "+project.Ref+" in the project volume (the objects are in it, the branch is not moved)", p.moveRef(theirs, mine)); err != nil {
		return err
	}
	if note != "" {
		fmt.Fprintln(std.Stdout, note)
	}
	fmt.Fprintln(std.Stdout, "synced: "+strings.TrimPrefix(project.Ref, "refs/heads/")+" in Underswell went from "+theirs+" to the folder's commit "+mine+"; the next task starts from it, and a task that was open can no longer land")
	return nil
}

// sameSubmodules refuses a sync that changes a submodule's commit in an open project: the project's image holds the
// files of the commits it was added with, and a sync does not make them again.
func sameSubmodules(ctx context.Context, r Runner, p recipe, theirs, mine string) error {
	var at [2]map[string]string
	for i, commit := range []string{theirs, mine} { // not diff-tree: it ends at settings for diffs that it cannot read
		res, err := must(ctx, r, "compare the submodules in the folder",
			git(append(append([]string{"-C", p.project.Folder}, gitPrefix...), "ls-tree", "-r", "-z", "--full-tree", commit)...))
		if err != nil {
			return err
		}
		at[i] = map[string]string{}
		for _, entry := range strings.Split(res.Stdout, "\x00") {
			if what, path, ok := strings.Cut(entry, "\t"); ok && strings.HasPrefix(what, "160000 ") {
				at[i][path] = what
			}
		}
	}
	for path := range at[0] {
		if at[0][path] != at[1][path] {
			return submoduleChanged(path)
		}
	}
	for path := range at[1] {
		if at[0][path] == "" {
			return submoduleChanged(path)
		}
	}
	return nil
}

func submoduleChanged(path string) error {
	return fmt.Errorf("the submodule %q changed since the project was added, and a sync does not bring its files: add the "+
		"project again: check the branch and the checkout of your folder, then underswell project add --open NEW-NAME FOLDER "+
		"with the options that you used before; nothing was changed", path)
}
