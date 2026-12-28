package tdd

// KindReactExpectedFiles names the React lander's input in its refusals.
const KindReactExpectedFiles = "tdd-react-expected-files"

// ReactExpectedFiles is the React lander's input (the Rust lander's form): Go's expected files and the language react,
// a field Go's one-step input refuses (as the React TDD input refuses expected_files). A React project is the whole
// repository, so its paths are any worktree paths, as Go's.
type ReactExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e ReactExpectedFiles) validate() error {
	var ps problems
	if e.Language != "react" {
		ps.add("language must be react")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeReactExpectedFiles reads the input strictly (decode), then checks it.
func DecodeReactExpectedFiles(raw []byte) (ReactExpectedFiles, error) {
	return decode[ReactExpectedFiles](KindReactExpectedFiles, raw)
}
