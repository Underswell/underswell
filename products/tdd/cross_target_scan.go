package tdd

import (
	"path"
	"slices"
	"strings"
)

// crossTargets is every cross-target GOOS a Go file of the tree names, sorted. It reads only the files go test ./...
// reads: none under testdata or vendor, under a name that starts with "." or "_", or under another module's go.mod. A
// file it cannot read is an error, so the check fails closed.
func crossTargets(sys ObserverSystem, root string, tree []string) ([]string, error) {
	modules := map[string]bool{}
	for _, f := range tree {
		if path.Base(f) == "go.mod" && path.Dir(f) != "." {
			modules[path.Dir(f)] = true
		}
	}
	var goos []string
	for _, f := range tree {
		if !strings.HasSuffix(f, ".go") || crossTargetSkipped(f, modules) {
			continue
		}
		src, err := sys.ReadFile(path.Join(root, f))
		if err != nil {
			return nil, err
		}
		for _, g := range crossTargetNames(f, src) {
			if crossTargetArch[g] != "" && !slices.Contains(goos, g) {
				goos = append(goos, g)
			}
		}
	}
	slices.Sort(goos)
	return goos, nil
}

// crossTargetSkipped reports whether go test ./... leaves the file f out.
func crossTargetSkipped(f string, modules map[string]bool) bool {
	for d := f; d != "."; d = path.Dir(d) {
		b := path.Base(d)
		if modules[d] || b == "testdata" || b == "vendor" || strings.HasPrefix(b, ".") || strings.HasPrefix(b, "_") {
			return true
		}
	}
	return false
}
