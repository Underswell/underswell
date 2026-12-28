package prep

import (
	"path"
	"slices"
	"strings"
)

// goInputNames are the files a Go preparation reads: module files at any depth (a replace into a subdirectory needs
// its go.mod). The workspace files are no input (GOWORK=off: a project that needs its go.work is a recorded limit) and
// neither is the vendor/ directory: go.sum is the lock.
var goInputNames = []string{"go.mod", "go.sum"}

// GoInputs are the files of paths (the start tree, slash separated) that a Go preparation reads, no source file.
func GoInputs(paths []string) []string {
	var out []string
	for _, p := range paths {
		name := path.Base(p)
		if slices.Contains(goInputNames, name) && !strings.HasPrefix(p, "vendor/") && !strings.Contains(p, "/vendor/") && !strings.HasPrefix(p, ".git/") && !strings.Contains(p, "testdata/") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
