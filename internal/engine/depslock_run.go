package engine

import (
	"context"
	"fmt"
	"strconv"

	"underswell/internal/evidence"
)

// quoteList is paths as quoted words, for a refusal.
func quoteList(paths []string) string {
	out := "["
	for i, p := range paths {
		if i > 0 {
			out += " "
		}
		out += strconv.Quote(p)
	}
	return out + "]"
}

// depsCommit stops the agent's containers, runs the helper and starts the sandbox container again, whatever the helper
// made: nothing writes to the repository while the helper does. A helper never runs after a stop that failed. The
// helper's own failure comes back as primary; a sandbox that does not start comes back as cleanup, apart from it.
func (e *Engine) depsCommit(ctx context.Context, a *attempt, run LockRunResult) (res LockCommitResult, primary, cleanup error) {
	p := e.cfg.DepsLock
	for _, c := range []string{IdentityName(a.id), a.sb.Container} {
		if primary = depsAlive(ctx, p.Stop(ctx, c)); primary != nil {
			primary = depsInfra{fmt.Sprintf("stopping %s: %v", c, primary), primary} // any failed stop is a problem, a refusal-shaped one too
			break
		}
	}
	if primary == nil {
		res, primary = p.Commit(ctx, LockCommitRequest{Attempt: a.id, Volume: run.Volume, Head: a.finalCommit, SHA256: run.SHA256, Blob: run.Blob, Env: []string{DepsHelperEnv}})
	}
	sctx, cancel := detached(ctx)
	defer cancel()
	if serr := p.Start(sctx, a.sb.Container); serr != nil {
		a.killed = true // a sandbox that did not start again is not inspected
		cleanup = fmt.Errorf("starting %s again: %w", a.sb.Container, serr)
	}
	return res, primary, cleanup
}

// depsEntry is the dependency-lock entry of a lock the run made for the manifest of tree.
func depsEntry(t depsTree, run LockRunResult) (evidence.Entry, error) {
	l := evidence.DependencyLock{Manifests: []string{depsManifest}, ManifestBlobs: []string{t.ManifestBlob}, LockPath: evidence.DependencyLockPath,
		LockBlob: run.Blob, LockSHA256: run.SHA256, Recipe: run.Recipe, RunID: run.RunID, Denied: run.Denied, Notices: run.Notices}
	if l.Denied == nil {
		l.Denied = map[string]int{}
	}
	if l.Notices == nil {
		l.Notices = []string{}
	}
	raw, err := l.Payload()
	if err == nil {
		_, err = evidence.DecodeDependencyLock(raw)
	}
	if err != nil {
		return evidence.Entry{}, fmt.Errorf("the entry: %w", err)
	}
	return evidence.NewEntry(evidence.KindDependencyLock, evidence.SubjectDependencyLock, raw)
}
