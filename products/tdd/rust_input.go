package tdd

import (
	"encoding/json"
	"strings"
)

// The Rust task input (rules 7 and 8): the same task-fixed input as DecodeInput, with the language "rust"; every named
// test's package is an integration test target (tests/<name>.rs or tests/<name>/main.rs, in the repository's or a
// workspace member's tests directory: the libtest decoder's package is the target's source path); every test path is a
// .rs file under a tests directory; no implementation entry lies in a tests directory (a target's modules and shared
// helpers sit there); and G5's rules with the Rust control files: manifests, the lock file, cargo configuration, build
// scripts and toolchain pins.
type rustInput Input

func (in rustInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != "rust" {
		ps.add("language must be rust")
	}
	Input(in).check(&ps)
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if !rustTarget(packageOf(name)) {
			ps.add("test %q must sit in an integration test target (tests/<name>.rs or tests/<name>/main.rs)", name)
		}
	}
	for _, entry := range in.Implementation {
		if strings.HasPrefix(entry, "tests/") || strings.Contains(entry, "/tests/") {
			ps.add("implementation path %q lies in a tests directory, where integration test targets and their modules sit", entry)
		}
	}
	ps = append(ps, profileInputProblems(Input(in), rustTestFile, rustControl)...)
	return ps.err()
}

// DecodeRustInput reads the task input of a Rust TDD task strictly.
func DecodeRustInput(raw []byte) (Input, error) {
	in, err := decode[rustInput](KindTaskInput, raw)
	return Input(in), err
}
