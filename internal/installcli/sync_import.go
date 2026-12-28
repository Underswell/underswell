package installcli

import (
	"context"
	"errors"
	"fmt"
)

// leftoverCmd is the command a person runs to remove what a failed import left in the volume:
// the files index-pack names tmp_pack_ in objects/pack, as the volume's uid, with no network.
func leftoverCmd(p recipe) string {
	return "docker run --rm --network=none " + volumeUser + " " + p.mount(false) + " --entrypoint=find " + p.image + " " + repoPath +
		"/objects/pack -maxdepth 1 -type f -name 'tmp_pack_*' -delete"
}

// importSaying is block 5 for the commits the volume lacks. The branch is not moved here. The
// pack is first checked with nothing written in the volume (checkPack), then made again and imported.
// When the check says that the history of the new commits cannot enter whole, the volume is cut at the
// new commit as well, and it returns why. When an import fails the volume is read again (importFailed).
func importSaying(ctx context.Context, env Env, p recipe, theirs, mine string) (string, error) {
	from, to, err := env.Runner.Pipe(ctx, p.packNew(theirs, mine), p.checkPack())
	if err != nil {
		return "", fmt.Errorf("the pack could not be checked: %w", err)
	}
	if why := refusedHistory(from, to); why != "" {
		p.project.BaseCommit = mine
		switch inImport, err := addCut(ctx, env.Runner, p); {
		case inImport:
			return "", importFailed(ctx, env, p, err.Error()+" and the branch was not moved")
		case err != nil:
			return "", fmt.Errorf("%w; the branch was not moved", err)
		}
		return "Underswell now starts also at commit " + mine + "; the earlier history of the new commits stays in your folder and is not copied (" + why + ")", nil
	}
	if from.Exit != 0 || to.Exit != 0 {
		return "", fmt.Errorf("the pack of the folder's new commits did not pass the check (pack-objects %d, index-pack %d: %s); nothing entered the volume and nothing was changed",
			from.Exit, to.Exit, lastLine(from.Stderr+to.Stderr))
	}
	if from, to, err = env.Runner.Pipe(ctx, p.packNew(theirs, mine), p.indexPack()); err != nil {
		return "", importFailed(ctx, env, p, "the import could not be run ("+err.Error()+") and the branch was not moved")
	}
	if from.Exit == 0 && to.Exit == 0 {
		return "", nil
	}
	return "", importFailed(ctx, env, p, fmt.Sprintf("the import failed (pack-objects %d, index-pack %d: %s) and the branch was not moved", from.Exit, to.Exit, lastLine(from.Stderr+to.Stderr)))
}

// importFailed is the end of every import into a registered volume that failed or was interrupted: index-pack may
// have left a file, and then the volume no longer validates.
func importFailed(ctx context.Context, env Env, p recipe, said string) error {
	if _, err := commitOf(context.WithoutCancel(ctx), env.Runner, "read the project volume", tipCmd(env.Images, p.project)); err != nil {
		return errors.New(said + "; the volume no longer validates (" + err.Error() + "): with no landing under way, remove the import's leftover: " + leftoverCmd(p))
	}
	return errors.New(said + "; the volume still validates and nothing else was changed")
}
