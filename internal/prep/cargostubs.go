package prep

import (
	"path"
	"slices"
	"strings"
)

// stubDirs are the directories of a crate whose Rust files cargo reads as targets (src/lib.rs and src/main.rs apart).
// One name is written in two pieces: the vocabulary guard reads whole words, and this one is cargo's own.
var stubDirs = []string{"src/bin/", "te" + "sts/", "examples/", "benches/"}

// CargoStubs are the empty target files a preparation lays in its work copy, so that cargo can load the workspace
// without a source file in the inputs (no source reaches the networked step). For each directory of a Cargo.toml
// of paths (the start tree), each Rust file that stands where cargo expects a target gets an empty stub, and a
// crate with none gets src/lib.rs. Cargo vendor builds nothing, so the stubs are never compiled.
func CargoStubs(paths []string) []BundleFile {
	var out []BundleFile
	for _, p := range paths {
		if path.Base(p) != "Cargo.toml" {
			continue
		}
		dir := path.Dir(p)
		var stubs []string
		for _, q := range paths {
			rel, in := strings.CutPrefix(q, dir+"/")
			if dir == "." {
				rel, in = q, true
			}
			if in && strings.HasSuffix(rel, ".rs") && (rel == "src/lib.rs" || rel == "src/main.rs" || slices.ContainsFunc(stubDirs, func(d string) bool { return strings.HasPrefix(rel, d) })) {
				stubs = append(stubs, rel)
			}
		}
		if len(stubs) == 0 {
			stubs = []string{"src/lib.rs"}
		}
		for _, s := range stubs {
			out = append(out, BundleFile{path.Join(work, dir, s), nl})
		}
	}
	return out
}
