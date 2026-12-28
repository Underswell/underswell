package tdd

// KindRustExpectedFiles names the Rust lander's input in its refusals.
const KindRustExpectedFiles = "tdd-rust-expected-files"

// RustExpectedFiles is the Rust lander's input: Go's expected files and the language rust, a field Go's one-step
// input refuses (as the Rust TDD input refuses expected_files). A Rust project is the whole repository, so its paths
// are any worktree paths, as Go's.
type RustExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e RustExpectedFiles) validate() error {
	var ps problems
	if e.Language != "rust" {
		ps.add("language must be rust")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeRustExpectedFiles reads the input strictly (decode), then checks it.
func DecodeRustExpectedFiles(raw []byte) (RustExpectedFiles, error) {
	return decode[RustExpectedFiles](KindRustExpectedFiles, raw)
}
