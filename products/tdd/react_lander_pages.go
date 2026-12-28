package tdd

import (
	"path"
	"strings"

	"underswell/internal/toolchain"
)

// The React lander decides an unchecked build with the start tree, which no candidate can change.

// reactRunFolder is the folder the observer builds in for these files, "" for the repository root. When the folders
// cannot be told apart the Node run fails, so only a run at the root can have passed.
func reactRunFolder(entries []ManifestEntry) string {
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		files = append(files, e.Path)
	}
	run, _ := toolchain.NodeFolder(files, "")
	return run
}

// startPage names the first page of the project in the start manifest, "" when it holds none.
func startPage(entries []ManifestEntry) string {
	has := map[string]bool{}
	for _, e := range entries {
		has[e.Path] = true
	}
	run := reactRunFolder(entries)
	for _, e := range entries {
		if isPage(e.Path, run, has) {
			return e.Path
		}
	}
	return ""
}

// isPage: named index.html or index.html.*, or in a folder index.html; not below a folder under the run folder that
// has its own package.json (a demo, an example, a documentation site).
func isPage(name, run string, has map[string]bool) bool {
	parts := strings.Split(name, "/")
	last := len(parts) - 1
	for i, c := range parts {
		if c == "index.html" || i == last && strings.HasPrefix(c, "index.html.") {
			return true
		}
		dir := strings.Join(parts[:i+1], "/")
		below := run == "" || strings.HasPrefix(dir, run+"/")
		if i < last && below && has[path.Join(dir, "package.json")] {
			return false
		}
	}
	return false
}
