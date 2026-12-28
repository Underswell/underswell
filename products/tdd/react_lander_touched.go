package tdd

import (
	"path"
	"slices"
	"strings"
)

// buildFilesTouched names the files the build reads that the task adds in the run folder, and, for a task of expected
// files, the ones it removes or changes anywhere. A dependency change changes package.json by its nature.
func buildFilesTouched(m [2]ProtectedTests, given bool) []string {
	final, start := map[string]ManifestEntry{}, map[string]bool{}
	for _, e := range m[1].Entries {
		final[e.Path] = e
	}
	var out []string
	for _, e := range m[0].Entries {
		start[e.Path] = true
		base := path.Base(e.Path)
		read := base == "index.html" || base == "package.json" || strings.HasPrefix(base, "vite.config.")
		if got, in := final[e.Path]; given && read && (!in || got != e) {
			out = append(out, e.Path)
		}
	}
	runs := []string{"", reactRunFolder(m[0].Entries)}
	for _, e := range m[1].Entries {
		if !start[e.Path] && slices.ContainsFunc(runs, func(run string) bool { return readByTheBuild(e.Path, run) }) {
			out = append(out, e.Path)
		}
	}
	return out
}

// readByTheBuild reports whether name, added, is the page, the package.json or a Vite configuration of the run folder.
func readByTheBuild(name, run string) bool {
	rel, in := name, true
	if run != "" {
		rel, in = strings.CutPrefix(name, run+"/")
	}
	page := rel == "index.html" || strings.HasPrefix(rel, "index.html.") || strings.HasPrefix(rel, "index.html/")
	config := strings.HasPrefix(rel, "vite.config.")
	return in && (page || rel == "package.json" || config)
}
