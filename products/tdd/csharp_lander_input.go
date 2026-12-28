package tdd

// KindCSharpExpectedFiles names the C# lander's input in its refusals.
const KindCSharpExpectedFiles = "tdd-csharp-expected-files"

// CSharpExpectedFiles is the C# lander's input (the Rust lander's form): Go's expected files and the language
// csharp, a field Go's one-step input refuses (as the C# TDD input refuses expected_files). A C# project is the
// whole repository, so its paths are any worktree paths, as Go's.
type CSharpExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e CSharpExpectedFiles) validate() error {
	var ps problems
	if e.Language != "csharp" {
		ps.add("language must be csharp")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeCSharpExpectedFiles reads the input strictly (decode), then checks it.
func DecodeCSharpExpectedFiles(raw []byte) (CSharpExpectedFiles, error) {
	return decode[CSharpExpectedFiles](KindCSharpExpectedFiles, raw)
}
