package tdd

import (
	"path"
	"slices"
	"strings"
)

// Tests a project already skips: a skip that cannot be placed outside the files the Analyst wrote is refused.

// testSources are the extensions of the test sources whose package can be read.
var testSources = []string{".go", ".cs", ".swift", ".rs", ".java", ".kt", ".py", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts"}

func testSource(f string) bool { return slices.Contains(testSources, path.Ext(f)) }

// goRun reports whether the test paths are Go's: a .go file or a directory.
func goRun(testPaths []string) bool {
	return slices.ContainsFunc(testPaths, func(tp string) bool { return strings.HasSuffix(tp, "/") || path.Ext(tp) == ".go" })
}

// writtenFiles are the files the Analyst added or changed, and tree is those and the files it started from. Without a
// start manifest nothing is known.
func writtenFiles(p PhaseRecord) (written, tree []string) {
	if p.StartManifest == nil {
		return nil, nil
	}
	start := map[ManifestEntry]bool{}
	for _, e := range p.StartManifest.Entries {
		start[e] = true
		tree = append(tree, e.Path)
	}
	for _, e := range p.Manifest.Entries {
		if !start[e] {
			written = append(written, e.Path)
		}
	}
	return written, append(tree, written...)
}
