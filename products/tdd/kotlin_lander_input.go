package tdd

// KindKotlinExpectedFiles names the Kotlin lander's input in its refusals.
const KindKotlinExpectedFiles = "tdd-kotlin-expected-files"

// KotlinExpectedFiles is the Kotlin lander's input (the Rust lander's form): Go's expected files and the language
// kotlin, a field Go's one-step input refuses (as the Kotlin TDD input refuses expected_files). A Kotlin project is
// the whole repository, so its paths are any worktree paths, as Go's.
type KotlinExpectedFiles struct {
	ExpectedFiles
	Language string
}

func (e KotlinExpectedFiles) validate() error {
	var ps problems
	if e.Language != "kotlin" {
		ps.add("language must be kotlin")
	}
	if err := e.ExpectedFiles.validate(); err != nil {
		ps.add("%v", err)
	}
	return ps.err()
}

// DecodeKotlinExpectedFiles reads the input strictly (decode), then checks it.
func DecodeKotlinExpectedFiles(raw []byte) (KotlinExpectedFiles, error) {
	return decode[KotlinExpectedFiles](KindKotlinExpectedFiles, raw)
}
