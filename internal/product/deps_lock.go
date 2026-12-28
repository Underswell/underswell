package product

import (
	"errors"
	"slices"
	"strconv"

	"underswell/internal/evidence"
)

// DepsLock is set by a product whose task input may ask for a dependency change instead of a code change (slice 5): the
// package manifests such a change may edit, and the lock file the engine regenerates for it. Nil, the default of every
// product, is a product with no such mode.
type DepsLock struct {
	Manifests []string // worktree-relative paths of the manifests the agent may edit, each a clean package.json path
	Lock      string   // worktree-relative path of the lock file the engine writes: package-lock.json
}

// HasDepsLock reports whether p takes a dependency change.
func (p Product) HasDepsLock() bool { return p.DepsLock != nil }

// Validate says what is wrong with d: no manifest, a manifest path that is no clean package.json path or is listed twice, or a
// lock file other than the one a dependency-lock entry names (evidence.DependencyLockPath).
func (d DepsLock) Validate() error {
	var problems []error
	if len(d.Manifests) == 0 {
		problems = append(problems, errors.New("the dependency lock names no manifest"))
	}
	for i, m := range d.Manifests {
		if !evidence.ManifestPathOK(m) {
			problems = append(problems, errors.New("the dependency lock manifest "+strconv.Quote(m)+" is no clean package.json path"))
		} else if slices.Contains(d.Manifests[:i], m) {
			problems = append(problems, errors.New("the dependency lock names the manifest "+strconv.Quote(m)+" twice"))
		}
	}
	if d.Lock != evidence.DependencyLockPath {
		problems = append(problems, errors.New("the dependency lock file is "+strconv.Quote(d.Lock)+", not "+evidence.DependencyLockPath))
	}
	return errors.Join(problems...)
}
