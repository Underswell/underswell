package tdd

import "slices"

// Gradle writes every exception of a test as <failure> (its errors count stays 0), where Surefire writes <error> for what
// is no java.lang.AssertionError. A report names only the thrown class, not its parents, so under Gradle a failed
// assertion is told by the exact class, the same for Java and Kotlin: the classes JUnit, AssertJ, Hamcrest, kotlin.test and
// the assert keyword throw. A subclass outside this list (a mock library's, a test's own) is errored: never a Red.
var gradleAssertions = []string{
	"java.lang.AssertionError", "org.assertj.core.error.AssertJMultipleFailuresError", "org.junit.ComparisonFailure",
	"org.opentest4j.AssertionFailedError", "org.opentest4j.MultipleFailuresError",
}

// gradleRedRule is what the Analyst of a Gradle task is told of gradleAssertions.
const gradleRedRule = " Gradle counts a failure as an assertion only when one of exactly these classes is thrown: java.lang.AssertionError, " +
	"org.opentest4j.AssertionFailedError, org.opentest4j.MultipleFailuresError, org.assertj.core.error.AssertJMultipleFailuresError " +
	"or org.junit.ComparisonFailure."

// gradleStatuses makes errored each failed case of a Gradle report whose failure element's type attribute is not exactly an
// assertion class: a missing or empty type is none, whatever the message says.
func gradleStatuses(files []VitestFile) {
	for _, f := range files {
		for i, c := range f.Cases {
			if c.Status == "failed" && !slices.Contains(gradleAssertions, c.failureType) {
				f.Cases[i].Status = "errored"
			}
		}
	}
}
