package tdd

import (
	"encoding/json"
	"path"
	"strings"
)

// The Java and Kotlin task inputs (rules 7 and 8; Kotlin on Maven): the same task-fixed input as DecodeInput, with the
// language "java" or "kotlin", every named test in a test file Surefire runs by default under src/test/java/ (.java) or
// src/test/kotlin/ (.kt), of the project or of a module (jvm_module.go), every path clean and relative (jvm_refuse.go),
// and the create-time rules of G5 with the Maven control files (Kotlin's adds *.kts, M0 Kotlin item 3). The test-scope
// package roots of rule 8 join each table before its profile is registered: Java's are
// images/sandbox/java/test-roots.txt, Kotlin's images/sandbox/kotlin/test-roots.txt, whose kotlin/ would match the
// source roots: java/kotlin/ and kotlin/kotlin/ instead.
var (
	mavenControl = []string{"*.class", "*.jar", ".mvn/", "META-INF/services/", "junit-platform.properties",
		"org/apache/maven/surefire/junitplatform/", "org/apache/maven/surefire/report/", "org/apiguardian/api/", "org/junit/jupiter/api/",
		"org/junit/jupiter/engine/", "org/junit/jupiter/params/", "org/junit/platform/commons/", "org/junit/platform/engine/",
		"org/junit/platform/launcher/", "org/opentest4j/", "pom.xml"}
	kotlinControl = []string{"*.class", "*.jar", "*.kts", ".mvn/", "META-INF/services/", "java/kotlin/",
		"junit-platform.properties", "kotlin/kotlin/", "org/apache/maven/surefire/junitplatform/",
		"org/apache/maven/surefire/report/", "org/apiguardian/api/", "org/intellij/", "org/jetbrains/",
		"org/junit/jupiter/api/", "org/junit/jupiter/engine/", "org/junit/jupiter/params/", "org/junit/platform/commons/",
		"org/junit/platform/engine/", "org/junit/platform/launcher/", "org/opentest4j/", "pom.xml"}
)

// mavenTestFile accepts a file under root, the project's or a module's, whose name, without ext, Surefire's default includes run: Test*, *Test,
// *Tests or *TestCase.
func mavenTestFile(root, ext string) func(string) bool {
	return func(p string) bool {
		name, ok := strings.CutSuffix(path.Base(p), ext)
		_, under := jvmModule(p, root)
		return ok && under && (strings.HasPrefix(name, "Test") || strings.HasSuffix(name, "Test") ||
			strings.HasSuffix(name, "Tests") || strings.HasSuffix(name, "TestCase"))
	}
}

func mavenValidate(in Input, language, root, ext string, control []string) error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != language {
		ps.add("language must be %s", language)
	}
	in.check(&ps)
	testFile := mavenTestFile(root, ext)
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		p := packageOf(name)
		if p != "" && !jvmNamed(p) {
			ps.add("test %q is not a clean relative path", name)
		}
		if !testFile(p) {
			ps.add("test %q must sit in a test file under %s of the project or a module%s", name, root, jvmNote(p, root, language))
		}
	}
	for _, p := range in.TestPaths {
		if !jvmNamed(p) {
			ps.add("test path %q is not a clean relative path", p)
		}
		if note := jvmNote(p, root, language); note != "" && !testFile(p) {
			ps.add("test path %q%s", p, note)
		}
	}
	for _, p := range in.Implementation {
		if !jvmClean(p) {
			ps.add("implementation path %q is not a clean relative path", p)
		}
	}
	ps = append(ps, profileInputProblems(in, testFile, control)...)
	return ps.err()
}

type javaInput Input

func (in javaInput) validate() error {
	return mavenValidate(Input(in), "java", "src/test/java/", ".java", mavenControl)
}

type kotlinInput Input

func (in kotlinInput) validate() error {
	return mavenValidate(Input(in), "kotlin", "src/test/kotlin/", ".kt", kotlinControl)
}

// DecodeJavaInput reads the task input of a Java TDD task strictly.
func DecodeJavaInput(raw []byte) (Input, error) {
	in, err := decode[javaInput](KindTaskInput, raw)
	return Input(in), err
}

// DecodeKotlinInput reads the task input of a Kotlin TDD task strictly.
func DecodeKotlinInput(raw []byte) (Input, error) {
	in, err := decode[kotlinInput](KindTaskInput, raw)
	return Input(in), err
}
