package planner

// testNameForm is how one language writes a test name: the required test of a valid open-tdd entry, its test path, an implementation
// path, a control file that no open-tdd entry of its language may name, and the rule from the test in the source to the name. A single quote stands for itself.
type testNameForm struct {
	Language, Test, TestPath, Code, Control, How string
}

// testNameForms is the one table of the names the Planner is taught: one row for Go (language empty) and one for each
// of tdd.Profiles(). preamble_names_test.go proves each row against the real decoder, and each name against the real
// naming code of its observer.
var testNameForms = []testNameForm{
	{"", "example.com/app.TestFlow", "flow_test.go", "app.go", "",
		"import path (module of go.mod plus directory), then a top-level Test function"},
	{"java", "src/test/java/a/BTest.java.TestaddsTwo", "src/test/java/a/BTest.java", "src/main/java/a/A.java", "pom.xml",
		"method addsTwo of class a.BTest; package and class names, ASCII letters, digits and _; declaring file path (module first: m/src/test/java/a/BTest.java); test files Test*, *Test, *Tests or *TestCase"},
	{"rust", "tests/b.rs.Testadds_two", "tests/b.rs", "src/lib.rs", "Cargo.toml",
		"fn adds_two at the top level of tests/b.rs or tests/b/main.rs, path from the repository root; no implementation in a tests directory"},
	{"csharp", "tests/A.Tests.TestBTests/AddsTwo", "tests/A.Tests/BTests.cs", "src/A/A.cs", "src/A/A.csproj",
		"[Fact] method of a top-level class: the .csproj directory (name ending in Test(s), Spec(s) or .test(s)), then class without namespace/method; the .csproj name without .csproj is its assembly name, unique in the repository; test files are .cs inside it"},
	{"kotlin", "src/test/kotlin/a/BTest.kt.Testadds%20two", "src/test/kotlin/a/BTest.kt", "src/main/kotlin/a/A.kt", "pom.xml",
		"function adds two of class a.BTest, path and class names as for java; test files named as for java"},
	{"python", "tests/test_b.py.Testtest_adds", "tests/test_b.py", "src/a/b.py", "pyproject.toml",
		"function test_adds; a method of class TestC is TestTestC/test_adds; named tests are in test_*.py or *_test.py, other test_paths may be .py files under tests/; implementation only in a package folder, root or src/"},
	{"react", "src/B.test.tsx.Testcart/adds%20one", "src/B.test.tsx", "src/A.tsx", "package.json",
		"describe cart, it adds one: each describe title, then the test title, no .each; a test outside describe has no name; test files *.test.ts(x) or *.spec.ts(x); paths lie in the package.json folder with the lock file"},
	{"angular", "src/b.spec.ts.Testcart/adds%20one", "src/b.spec.ts", "src/a.ts", "package.json",
		"titles as for react; test files *.spec.ts or *.test.ts; paths lie in the angular.json folder"},
}
