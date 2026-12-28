package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"underswell/internal/evidence"
)

// depsVerify checks what the helper made, from the worktree itself: one new commit whose only parent is the agent's final commit, which
// changes package-lock.json alone, has the tree the helper named, keeps the agent's manifest, holds the lock the run made (by blob id and
// by sha256 of its bytes), and is the worktree's HEAD.
func (e *Engine) depsVerify(ctx context.Context, a *attempt, final string, after depsTree, res LockCommitResult, run LockRunResult) error {
	if !depsObjectID.MatchString(res.Commit) || !depsObjectID.MatchString(res.Tree) {
		return &DepsRefusal{"commit", "the helper named no commit or no tree"}
	}
	out, err := e.depsGit(ctx, a, depsListCap, "rev-list", "--parents", "-n", "1", res.Commit)
	if err != nil {
		return err
	}
	parents, err := depsLine("rev-list", "a commit and its parents", out, depsParentsLine)
	if err != nil {
		return err
	}
	if parents != res.Commit+" "+final {
		return &DepsRefusal{"commit", "the lock commit " + res.Commit + " is not one commit on " + final}
	}
	paths, err := e.depsChanged(ctx, a, final, res.Commit)
	if err != nil {
		return err
	}
	if len(paths) != 1 || paths[0] != evidence.DependencyLockPath {
		return &DepsRefusal{"commit", fmt.Sprintf("the lock commit changes %q, not package-lock.json alone", paths)}
	}
	if tree, err := e.depsID(ctx, a, res.Commit+"^{tree}"); err != nil {
		return err
	} else if tree != res.Tree {
		return &DepsRefusal{"commit", "the helper named tree " + res.Tree + ", the lock commit has tree " + tree}
	}
	t, err := e.depsRead(ctx, a, res.Commit)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(t.Files.Lock)
	switch {
	case t.ManifestBlob != after.ManifestBlob:
		return &DepsRefusal{"commit", "the lock commit holds package.json blob " + t.ManifestBlob + ", not the agent's " + after.ManifestBlob}
	case t.LockBlob != run.Blob:
		return &DepsRefusal{"commit", "the lock commit holds blob " + t.LockBlob + ", not the lock the run made (" + run.Blob + ")"}
	case hex.EncodeToString(sum[:]) != run.SHA256:
		return &DepsRefusal{"commit", "the lock commit's bytes have sha256 " + hex.EncodeToString(sum[:]) + ", not the run's " + run.SHA256}
	}
	if head, err := e.depsID(ctx, a, "HEAD"); err != nil {
		return err
	} else if head != res.Commit {
		return &DepsRefusal{"commit", "the worktree's HEAD is not the lock commit " + res.Commit}
	}
	return nil
}

// depsID is the one object id git rev-parse names for rev.
func (e *Engine) depsID(ctx context.Context, a *attempt, rev string) (string, error) {
	out, err := e.depsGit(ctx, a, depsListCap, "rev-parse", rev)
	if err != nil {
		return "", err
	}
	return depsLine("rev-parse", "one object id", out, depsIDLine)
}
