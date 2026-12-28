package tdd

// KindPythonExpectedFiles names the Python lander's input in its refusals.
const KindPythonExpectedFiles = "tdd-python-expected-files"

// PythonExpectedFiles is the Python lander's input (the Rust lander's form): Go's expected files and the language
// python, a field Go's one-step input refuses (as the Python TDD input refuses expected_files). A Python project is
// the whole repository, so its paths are any worktree paths, as Go's.
type PythonExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e PythonExpectedFiles) validate() error {
	var ps problems
	if e.Language != "python" {
		ps.add("language must be python")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodePythonExpectedFiles reads the input strictly (decode), then checks it.
func DecodePythonExpectedFiles(raw []byte) (PythonExpectedFiles, error) {
	return decode[PythonExpectedFiles](KindPythonExpectedFiles, raw)
}
