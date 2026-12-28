package engine

import (
	"maps"
	"path"
	"slices"

	"underswell/internal/prep"
	"underswell/internal/toolchain"
)

// goNames refuses a plan that carries a file a Go preparation does not read, before anything is staged: every file of the
// plan and every datum must be a go.mod or a go.sum of the repository that prep.GoInputs takes (no go.work, no vendor/,
// no .git/, no testdata/, no path that climbs). A plan built by hand cannot supply configuration the tree reader leaves out.
func goNames(files []prep.File, data map[string][]byte) error {
	names := slices.Sorted(maps.Keys(data))
	for _, f := range files {
		names = append(names, f.Path)
	}
	for _, n := range names {
		if got := prep.GoInputs([]string{n}); len(got) != 1 || got[0] != n || path.Clean(n) != n || path.IsAbs(n) || n == ".." || len(n) > 2 && n[:3] == "../" {
			return &toolchain.Refusal{What: "the file " + n, File: n, Line: 1, Why: "a Go preparation reads go.mod and go.sum files of the repository only, and the plan carries this file"}
		}
	}
	return nil
}
