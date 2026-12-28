package tdd

import (
	"path"
	"slices"
	"strings"
)

// skipPlaces is every place a skipped test of the package pkg can be. A Go package is an import path: its place is the
// longest directory of the tree that holds Go files and ends the path, else the module root "."; the root is a place
// too when no package of the run is shorter (which covers the common beginning of them all). Elsewhere the package is
// the place, but a C# test project at the repository root is named by its file and its place is the root.
func skipPlaces(pkg string, tree, seen []string, goRun bool) []string {
	if !goRun {
		if csharpRootUnit(pkg) {
			return []string{"."}
		}
		return []string{pkg}
	}
	best := ""
	for _, f := range tree {
		dir := path.Dir(f)
		ends := pkg == dir || strings.HasSuffix(pkg, "/"+dir)
		if path.Ext(f) == ".go" && dir != "." && len(dir) > len(best) && ends {
			best = dir
		}
	}
	switch {
	case best == "":
		return []string{"."}
	case !slices.ContainsFunc(seen, func(o string) bool { return len(o) < len(pkg) }):
		return []string{best, "."}
	}
	return []string{best}
}

// analystSkips splits the skip records of the phase into those that are or may be tests of the files the Analyst
// wrote, and those that cannot be placed outside them.
func analystSkips(p PhaseRecord) (mine, unplaced []Skip) {
	isGo := goRun(p.Input.TestPaths)
	written, tree := writtenFiles(p)
	known := slices.ContainsFunc(written, testSource)
	set := skipsOf(p.Result)
	for _, k := range set.Records {
		places := skipPlaces(k.Package, tree, set.Packages, isGo)
		switch {
		case !known:
			unplaced = append(unplaced, k)
		case slices.ContainsFunc(written, func(f string) bool {
			return slices.ContainsFunc(places, func(at string) bool { return mayHold(f, at, isGo) })
		}):
			mine = append(mine, k)
		}
	}
	return mine, unplaced
}

// mayHold reports whether the written file f may hold a test of the place at.
func mayHold(f, at string, goRun bool) bool {
	if f == at {
		return true
	}
	switch ext := path.Ext(f); {
	case goRun:
		return ext == ".go" && path.Dir(f) == at
	case ext == ".cs": // the place is the test project's directory, at or above the file's
		for d := path.Dir(f); ; d = path.Dir(d) {
			if at == d {
				return true
			}
			if d == "." {
				return false
			}
		}
	case ext == ".swift":
		id, ok := swiftFileID(f)
		return !ok || at == id
	case ext == ".rs" && !rustTarget(f): // a module: any integration target may declare it
		return rustTarget(at)
	}
	return false
}
