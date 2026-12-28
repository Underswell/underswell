package tdd

import (
	"bytes"
	"strings"
)

func (l *observerBuildLog) Write(p []byte) (int, error) {
	for _, c := range p {
		if c == 10 {
			l.end()
		} else if len(l.partial) < 4096 {
			l.partial = append(l.partial, c)
		} else {
			l.long = true
		}
	}
	return l.to.Write(p)
}

// end takes the line read so far. One longer than the cap says nothing: how it ends is not known.
func (l *observerBuildLog) end() {
	if l.long {
		l.next = 0
	} else {
		l.line(string(bytes.TrimSuffix(l.partial, []byte{13})))
	}
	l.partial, l.long = l.partial[:0], false
}

func (l *observerBuildLog) line(s string) {
	if l.gradle {
		l.gradleLine(s)
		return
	}
	l.errors = l.errors || strings.HasPrefix(s, "[ERROR] ")
	switch {
	case s == "[INFO] BUILD SUCCESS" || s == "[INFO] BUILD FAILURE":
		l.other = "" // Maven names its failed goals after this line; a test printed what came before it
	case strings.HasPrefix(s, "[INFO] Reactor Summary"):
		l.inside, l.summary, l.skipped = true, true, ""
	case strings.HasPrefix(s, "[INFO] ------"):
		l.inside = false
	case l.inside && l.skipped == "" && strings.HasSuffix(s, " SKIPPED"):
		l.skipped = s
	case strings.HasPrefix(s, "[ERROR] Failed to execute goal ") && !mavenTestsFailed(s):
		// A compiler's failure counts with exit code 0 too (--fail-never); any other goal only in a failed run.
		if l.other == "" || !mavenCompilerFailed(l.other) && mavenCompilerFailed(s) {
			l.other = s
		}
	}
}

// failure is the named failure of the build beside its failing tests, or "". code is the test step's exit code; several
// says that the Maven project has modules, so a failed run owes a reactor summary.
func (l *observerBuildLog) failure(code int, several bool) string {
	if len(l.partial) > 0 {
		l.end()
	}
	switch {
	case code < 0: // a signal is not the build's failure; a compiler's failure already read stays one
		if mavenCompilerFailed(l.other) || gradleCompilerFailed(l.other) {
			return l.other
		}
		return ""
	case l.other != "" && (l.gradle || code != 0 || mavenCompilerFailed(l.other)):
		return l.other
	case code != 0 && l.skipped != "":
		return l.skipped
	case code != 0 && several && !l.summary && l.errors:
		return "the Maven output has no build summary, so it is not known that every module was built: " +
			"remove -q or --quiet from .mvn/maven.config"
	}
	return ""
}
