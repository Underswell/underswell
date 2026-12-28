package tdd

// KindJavaExpectedFiles names the Java lander's input in its refusals.
const KindJavaExpectedFiles = "tdd-java-expected-files"

// JavaExpectedFiles is the Java lander's input (the Rust lander's form): Go's expected files and the language java, a
// field Go's one-step input refuses (as the Java TDD input refuses expected_files). A Java project is the whole
// repository, so its paths are any worktree paths, as Go's.
type JavaExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e JavaExpectedFiles) validate() error {
	var ps problems
	if e.Language != "java" {
		ps.add("language must be java")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeJavaExpectedFiles reads the input strictly (decode), then checks it.
func DecodeJavaExpectedFiles(raw []byte) (JavaExpectedFiles, error) {
	return decode[JavaExpectedFiles](KindJavaExpectedFiles, raw)
}
