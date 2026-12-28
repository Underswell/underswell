package tdd

import (
	"path"
	"strings"
)

// The Rust control files: manifests, the lock file, cargo configuration, build scripts and toolchain pins.
var rustControl = []string{".cargo/", "Cargo.lock", "Cargo.toml", "build.rs", "rust-toolchain", "rust-toolchain.toml"}

// rustTarget accepts the source path of an integration test target.
func rustTarget(p string) bool {
	dir := path.Dir(p)
	if path.Base(p) == "main.rs" && path.Base(dir) != "tests" {
		dir = path.Dir(dir)
	}
	return strings.HasSuffix(p, ".rs") && path.Base(dir) == "tests"
}

// rustTestFile accepts a .rs file under a tests directory.
func rustTestFile(p string) bool {
	return strings.HasSuffix(p, ".rs") && (strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/"))
}
