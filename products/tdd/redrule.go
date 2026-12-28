package tdd

const jvmRed = "Make the required test a plain @Test (not parameterized) in the class its path names; it takes no parameters: a temporary directory or TestInfo goes into a field or a setup method. " +
	"Fail by an assertion (assertEquals, assertTrue, assertThrows, fail), not a compile error or other exception. " +
	"Test sources must compile at the base commit: use reflection for what does not exist yet and fail by an assertion if that throws."

// compiledRed are the rows of the compiled languages: a test that does not compile is no Red.
var compiledRed = map[string]redRule{
	"go": {"Make the required test fail with t.Error, t.Errorf, t.Fatal or t.Fatalf and a message: a compile error, a panic, a timeout, a skip or a bare t.Fail or t.FailNow is not counted. " +
		"Everything must compile and pass go vet at the base commit (printf formats match their arguments), so the test uses only what already exists.",
		"Every package, with its tests, must also type-check and pass go vet (printf formats match their arguments) under each GOOS its build constraints name.", ""},
	"rust": {"Make the required test fail by a panic in it (assert!, assert_eq!, panic!): a compile error, a process exit or abort and an ignored test are not counted. " +
		"Every test target must compile at the base commit, so the test uses only items that already exist.", "",
		"Cargo.lock, build.rs or rust-toolchain"},
	"java":   {jvmRed, "", "pom.xml, .mvn/ or junit-platform.properties"},
	"kotlin": {jvmRed, "", "pom.xml, *.kts or .mvn/"},
	"csharp": {"Make the required test a plain [Fact] (not a Theory, no DisplayName) that fails by an Assert: a compile error, a skip or a crash of the test host is not counted. " +
		"The solution must build at the base commit, so reach a type or member that does not exist yet by reflection and Assert that it is there.", "",
		"*.csproj, global.json or packages.lock.json"},
}

// ruleFor is the row of language; a language with no row has no text.
func ruleFor(language string) redRule {
	if r, ok := compiledRed[language]; ok {
		return r
	}
	return scriptRed[language]
}
