package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/evidence"
)

// depsRead reads the manifest and the lock of the root of commit: both must be plain files; the manifest must exist. Every blob read is
// checked against the id it was asked by.
func (e *Engine) depsRead(ctx context.Context, a *attempt, commit string) (depsTree, error) {
	var t depsTree
	list, err := e.depsGit(ctx, a, depsListCap, "ls-tree", "-z", commit, "--", depsManifest, evidence.DependencyLockPath)
	if err != nil {
		return t, err
	}
	recs, err := depsRecords("ls-tree", list)
	if err != nil {
		return t, err
	}
	ids, seen, odd := map[string]string{}, map[string]bool{}, []string{}
	for _, rec := range recs { // the whole answer is judged as an answer first, whatever its order; only then are its files judged
		m, o, name := depsLsLine.FindStringSubmatch(rec), depsLsOther.FindStringSubmatch(rec), ""
		switch {
		case m != nil:
			name = m[2]
		case o != nil:
			name = o[2]
		default:
			return t, fmt.Errorf("git ls-tree: the record %q is not a tree entry", rec)
		}
		if seen[name] {
			return t, fmt.Errorf("git ls-tree: lists %s twice", name)
		}
		seen[name] = true
		if m != nil {
			ids[name] = m[1]
		} else {
			odd = append(odd, fmt.Sprintf("%q", rec))
		}
	}
	if len(odd) > 0 {
		slices.Sort(odd)
		return t, &DepsRefusal{"files", fmt.Sprintf("commit %s holds %s at the root, not a plain file named package.json or package-lock.json", commit, strings.Join(odd, ", "))}
	}
	if ids[depsManifest] == "" {
		return t, &DepsRefusal{"files", "commit " + commit + " has no package.json at the root"}
	}
	t.ManifestBlob, t.LockBlob = ids[depsManifest], ids[evidence.DependencyLockPath]
	if t.Files.Manifest, err = e.depsBlob(ctx, a, depsManifestCap, t.ManifestBlob); err != nil {
		return t, err
	}
	if t.LockBlob != "" {
		t.Files.HasLock = true
		t.Files.Lock, err = e.depsBlob(ctx, a, depsLockCap, t.LockBlob)
	}
	return t, err
}
