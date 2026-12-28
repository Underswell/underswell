package prep

import (
	"path"
	"slices"
	"strings"
)

// CargoInputs are the files of paths (the start tree, slash separated) that a cargo preparation reads: every
// Cargo.toml and Cargo.lock, and the toolchain pin at the root. Never a .cargo/ directory at any depth (the
// repository's configuration may redirect the sources, R-1; nor a Cargo.toml inside one), vendor/ (the lock file is
// the source of truth), build.rs or any Rust source.
func CargoInputs(paths []string) []string {
	var out []string
	for _, p := range paths {
		name := path.Base(p)
		root := path.Dir(p) == "."
		keep := name == "Cargo.toml" || name == "Cargo.lock" || root && (name == "rust-toolchain" || name == "rust-toolchain.toml")
		if keep && !strings.HasPrefix(p, ".git/") && !strings.HasPrefix(p, "vendor/") && !strings.Contains(p, "/vendor/") && !strings.HasPrefix(p, "target/") &&
			!strings.HasPrefix(p, ".cargo/") && !strings.Contains(p, "/.cargo/") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
