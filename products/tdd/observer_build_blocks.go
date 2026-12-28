package tdd

import (
	"io"
	"strings"
)

// A JVM build goes on past a module that does not compile. observerBuildLog passes the test step's output on to "to"
// and reads, line by line, what the build tool says failed. Output it does not recognize says nothing.
type observerBuildLog struct {
	to      io.Writer
	gradle  bool
	partial []byte
	long    bool   // the line being read is longer than the cap
	next    int    // Gradle: the lines still expected after "What went wrong"
	task    string // Gradle: the line that names the failed task
	other   string // the first named failure that is no failing test
	skipped string // Maven: the first module the reactor summary says was not built
	inside  bool   // Maven: in the reactor summary
	summary bool   // Maven: a reactor summary was printed
	errors  bool   // Maven: an error line in Maven's plain form was printed
}

func mavenTestsFailed(s string) bool {
	return strings.HasPrefix(s, "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-surefire-plugin:") &&
		strings.Contains(s, ":test (") && strings.HasSuffix(s, ": There are test failures.")
}

func mavenCompilerFailed(s string) bool {
	goal := strings.TrimPrefix(s, "[ERROR] Failed to execute goal ")
	return strings.HasPrefix(goal, "org.apache.maven.plugins:maven-compiler-plugin:") ||
		strings.HasPrefix(goal, "org.jetbrains.kotlin:kotlin-maven-plugin:") && strings.Contains(goal, "compile (")
}

// gradleCompilerFailed says that s names a failed Gradle task whose own name starts with compile.
func gradleCompilerFailed(s string) bool {
	task, _, _ := strings.Cut(s, "'.")
	return strings.HasPrefix(task, "Execution failed for task '") &&
		strings.HasPrefix(task[strings.LastIndex(task, ":")+1:], "compile")
}

// gradleLine reads Gradle's failure blocks: the task line and the first line of its cause.
func (l *observerBuildLog) gradleLine(s string) {
	next := l.next
	l.next = 0
	switch {
	case s == "BUILD SUCCESSFUL" || strings.HasPrefix(s, "BUILD SUCCESSFUL ") || strings.HasPrefix(s, "FAILURE: "):
		l.other = "" // Gradle's own blocks come after this line; a test printed what came before it
	case s == "* What went wrong:":
		l.next = 2
	case next == 2 && strings.HasPrefix(s, "Execution failed for task '") && strings.HasSuffix(s, "'."):
		l.next, l.task = 1, s
	case next == 1 && !strings.HasPrefix(s, "> There were failing tests") &&
		(l.other == "" || !gradleCompilerFailed(l.other) && gradleCompilerFailed(l.task)):
		l.other = l.task + " " + s
	}
}
