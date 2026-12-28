package tdd

import (
	"maps"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// depsFileReasons compares the start and final trees of a dependency change with its dependency-lock entry.
func depsFileReasons(dl product.DepsLock, lock evidence.DependencyLock, start, final map[string]ManifestEntry) []string {
	var rs []string
	for _, p := range lock.Manifests {
		if !slices.Contains(dl.Manifests, p) {
			rs = append(rs, "the dependency lock names "+p+", which the product does not change")
		}
	}
	paths := slices.Sorted(maps.Keys(start))
	for _, p := range slices.Sorted(maps.Keys(final)) {
		if _, in := start[p]; !in {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	for _, p := range paths {
		s, was := start[p]
		e, in := final[p]
		switch {
		case s == e && was == in:
		case p != dl.Lock && !slices.Contains(lock.Manifests, p):
			rs = append(rs, "the candidate changes "+p+", which a dependency change does not")
		case !in:
			rs = append(rs, p+" is removed")
		}
	}
	for _, p := range append(slices.Clone(lock.Manifests), dl.Lock) {
		e, in := final[p]
		if _, was := start[p]; !in && !was && p != dl.Lock {
			rs = append(rs, p+" is absent from both trees")
		}
		if in && e.Mode != ModeFile && e.Mode != ModeExec {
			rs = append(rs, p+" is not a regular file")
		}
	}
	switch e, in := final[dl.Lock]; {
	case !in:
		rs = append(rs, dl.Lock+" is absent, the dependency lock expects sha256:"+lock.LockSHA256)
	case e.ContentDigest != "sha256:"+lock.LockSHA256:
		rs = append(rs, dl.Lock+" is "+e.ContentDigest+", the dependency lock expects sha256:"+lock.LockSHA256)
	}
	return rs
}
