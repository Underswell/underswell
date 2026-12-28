package tdd

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"underswell/internal/product"
)

// G5 (F-5): the control files of a profile (build files, lockfiles, runner config, setup and shadowing files) may
// change in no phase, not even inside the phase's own write paths, and no symlink may be added, changed or removed (a
// symlinked node_modules or org/junit directory shadows as well as a real one). A control pattern is one of:
//   - "name": that base name at any depth (pom.xml, conftest.py);
//   - "*.ext": a base name ending in .ext at any depth (*.class, *.pyc);
//   - "a/b/": the directories a/b, in that order, at any depth (node_modules/, org/junit/);
//   - "a/b/name": exactly that repository path;
//   - "/a/": the directory a at the repository root only.

// controlMatch reports whether the repository path matches the control pattern.
func controlMatch(pattern, path string) bool {
	dir, base := "", path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		dir, base = path[:i+1], path[i+1:]
	}
	switch {
	case strings.HasPrefix(pattern, "/"):
		return strings.HasSuffix(pattern, "/") && strings.HasPrefix(path, pattern[1:])
	case strings.HasSuffix(pattern, "/"):
		return strings.HasPrefix(dir, pattern) || strings.Contains(dir, "/"+pattern)
	case strings.HasPrefix(pattern, "*."):
		return strings.HasSuffix(base, pattern[1:])
	case strings.Contains(pattern, "/"):
		return path == pattern
	}
	return base == pattern
}

// checkControlPatterns refuses a pattern outside the grammar above, so a profile's table cannot hold one that
// silently matches nothing.
func checkControlPatterns(patterns []string) error {
	var ps problems
	ps.list("control patterns", patterns, true)
	ps.sortedUnique("control patterns", patterns)
	for _, p := range patterns {
		rest := strings.TrimPrefix(p, "*.")
		bad := rest == "" || strings.Contains(rest, "*") || rest != p && strings.Contains(rest, "/") || strings.HasPrefix(p, "/") && !strings.HasSuffix(p, "/") || strings.IndexFunc(p, unicode.IsSpace) >= 0
		for _, c := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/"), "/") {
			bad = bad || c == "" || c == "." || c == ".."
		}
		if bad {
			ps.add("control pattern %q is outside the grammar", p)
		}
	}
	return ps.err()
}

// controlMark names control files that no pattern can: it is given the path and the files of both sides.
type controlMark = func(path string, has func(string) bool) string

// controlChanges names, sorted, every path added, changed or removed between the entries ref and got that matches a
// control pattern, is named by a mark, is a symlink or a submodule on either side, or is what a protected link of ref
// leads to, write paths included (it is not changedPaths, which frees them).
func controlChanges(ref, got []ManifestEntry, patterns []string, marks ...controlMark) []string {
	a, b := map[string]ManifestEntry{}, map[string]ManifestEntry{}
	for _, e := range ref {
		a[e.Path] = e
	}
	for _, e := range got {
		b[e.Path] = e
	}
	has := func(p string) bool {
		_, to, _ := followLinks(a, p)
		return slices.ContainsFunc([]string{p, to}, func(n string) bool {
			_, inA := a[n]
			_, inB := b[n]
			return inA || inB
		})
	}
	control := guarded(a, func(p string) bool {
		return slices.ContainsFunc(marks, func(m controlMark) bool { return m != nil && m(p, has) != "" }) ||
			slices.ContainsFunc(patterns, func(pt string) bool { return controlMatch(pt, p) })
	})
	removed := guarded(a, func(p string) bool { return indexRemoved(patterns, p, has) })
	var out []string
	for path := range union(a, b) {
		ea, inA := a[path]
		eb, inB := b[path]
		if (inA != inB || ea != eb) && (ea.Mode == ModeSymlink || eb.Mode == ModeSymlink || ea.Mode == ModeGitlink || eb.Mode == ModeGitlink || control(path) || inA && !inB && removed(path)) {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	if len(out) > maxNamed {
		out = append(out[:maxNamed], fmt.Sprintf("and %d more", len(out)-maxNamed))
	}
	return out
}

// indexRemoved reports whether name is the index.html of a Node folder, in a table that keeps it.
func indexRemoved(patterns []string, name string, has func(string) bool) bool {
	return slices.Contains(patterns, keptIndex) && path.Base(name) == "index.html" && has(path.Join(path.Dir(name), "package.json"))
}

// controlFiles judges a phase as protectedTests chooses its reference (the start manifest for the Analyst, the
// Analyst's manifest after): any control file changed refuses it. G4 makes it a gate of each new profile.
func controlFiles(s PhaseSet, patterns []string, marks ...controlMark) product.Judgment {
	var ps problems
	var ref []ManifestEntry
	switch {
	case s.Phase.phase() == Analyst && s.Phase.StartManifest != nil:
		ref = s.Phase.StartManifest.Entries
	case s.Phase.phase() != Analyst && len(s.Predecessors) != 0:
		ref = s.Predecessors[0].Manifest.Entries
	default:
		ps.add("no reference manifest for the control files")
		return judgment(ps)
	}
	if changed := controlChanges(ref, s.Phase.Manifest.Entries, patterns, marks...); len(changed) > 0 {
		ps.add("control files changed: %s", strings.Join(changed, ", "))
	}
	return judgment(ps)
}
