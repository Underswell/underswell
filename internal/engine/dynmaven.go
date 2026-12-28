package engine

import (
	"fmt"
	"slices"
	"strings"

	"underswell/internal/product"
	"underswell/internal/toolchain"
)

// markerDirectory refuses a tree in which a Maven marker path is a directory: it switches a profile on as a marker file
// does, and a preparation reproduces marker files only. Limit: files is the tree listing, which holds regular files of
// a valid path only, so a marker directory whose every file is a link or has another kind of path (a control character,
// more than 512 bytes) is not seen here; the control gate still refuses every edit under it.
func markerDirectory(files []string) error {
	has := func(p string) bool { return slices.Contains(files, p) }
	for _, p := range files {
		if m := toolchain.MavenMarker(p, has); m != "" && m != p {
			return &toolchain.Refusal{What: "a Maven profile marker that is a directory", File: m,
				Why: "it switches a profile on and a preparation reproduces marker files only: make it a file or remove it"}
		}
	}
	return nil
}

// markerImplementation refuses a workflow's task whose every implementation path is a Maven marker path or lies under
// one: the control gate refuses every edit of those, so no implementation is left to write. With one other path the
// task is accepted: nothing requires a phase to edit each listed path.
func markerImplementation(p product.Product, input []byte, files []string) error {
	if len(p.Workflow) < 2 || p.Input == nil || p.Input.Writes == nil {
		return nil
	}
	writes, err := p.Input.Writes(input, 1) // the second step's: the implementation paths
	if err != nil {
		return fmt.Errorf("the input's implementation paths: %w", err)
	}
	has := func(q string) bool { return slices.Contains(files, q) }
	first, marker := "", ""
	for _, w := range writes {
		m := toolchain.MavenMarker(strings.TrimSuffix(w, "/"), has)
		if m == "" {
			return nil
		}
		if marker == "" {
			first, marker = w, m
		}
	}
	if marker != "" {
		return fmt.Errorf("every implementation path is, or lies under, a Maven profile marker (%q: the Maven profile marker %q): "+
			"a marker switches a build profile on, so no phase may edit it: name a path the task can change", first, marker)
	}
	return nil
}
