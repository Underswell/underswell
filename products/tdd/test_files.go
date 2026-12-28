package tdd

import "strings"

// TestFiles says which committed paths are test files of a language, by the rule its task input is checked with, and
// how that rule reads to a person. The Go suffix is a convention
// taken here: the Go task input takes any path. A language with no rule here has ok false. For Rust only the tests/ folder is seen:
// tests inside source files are not looked at.
func TestFiles(language string) (names string, match func(string) bool, ok bool) {
	jvm := "Test*, *Test, *Tests or *TestCase"
	switch language {
	case "go":
		return "*_test.go", func(p string) bool { return strings.HasSuffix(p, "_test.go") }, true
	case "java":
		return jvm + " .java files under src/test/java/", mavenTestFile("src/test/java/", ".java"), true
	case "kotlin":
		return jvm + " .kt files under src/test/kotlin/", mavenTestFile("src/test/kotlin/", ".kt"), true
	case "csharp":
		return ".cs files under a *Test, *Tests, *Spec, *Specs, *.test or *.tests directory", csharpTestFile, true
	case "python":
		return "test_*.py, *_test.py", pythonTestModule, true
	case "react":
		return "*.test.ts, *.test.tsx, *.spec.ts, *.spec.tsx", reactTestFile, true
	case "angular":
		return "*.spec.ts, *.test.ts", angularSpecFile, true
	case "rust":
		return ".rs files under tests/, tests inside source files were not looked at", rustTestFile, true
	}
	return "", nil, false
}
