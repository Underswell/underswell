package toolchain

import "fmt"

// gradleFloor is the oldest Gradle this release prepares with a JDK 17: before 6.9 the measured builds do not compile
// Java there, and before 7.2 Gradle does not compile a Groovy build script there. Measured with real Gradle versions.
const (
	gradleFloor       = "6.9"
	gradleGroovyFloor = "7.2"
	// The same on a JDK 21: Kotlin builds were measured from 6.9.4, Groovy scripts compile from 8.2.
	gradleFloor21  = "6.9.4"
	gradleGroovy21 = "8.2"
)

// GradleRuns refuses, naming the declaring file, a Gradle n this release cannot prepare. groovy says a root build or
// settings script is written in Groovy. jdk is the major the project would run on; only 17 and 21 were measured, so
// only they get a version and JDK to use. declared is the project's JDK need, if any.
func GradleRuns(n Need, groovy bool, jdk string, declared Need) error {
	floor := gradleFloor
	if groovy {
		floor = gradleGroovyFloor
	}
	if compareVersions(n.Version, floor) >= 0 {
		return nil
	}
	refusal := &Refusal{"the gradle " + n.Version, n.From.File, n.From.Line, ""}
	if jdk != "17" && jdk != "21" {
		refusal.Why = "Gradle " + n.Version + " was not measured with JDK " + jdk + "; use a Gradle wrapper that supports it"
		return refusal
	}
	oldest := floor
	if jdk == "21" {
		oldest = gradleFloor21
		if groovy {
			oldest = gradleGroovy21
		}
	}
	why := "this release cannot prepare Gradle " + n.Version + " here"
	if declared.Version != "" && compareVersions(jdk, "17") > 0 {
		why += fmt.Sprintf(" with the declared JDK %s (%s:%d)", declared.Version, declared.From.File, declared.From.Line)
	}
	refusal.Why = why + "; the oldest version it runs is " + oldest + " with JDK " + jdk
	return refusal
}

// GradleJDK is "17" when a project declares no JDK and the policy's default jdk was measured to fail with its Gradle
// n: a Groovy script before Gradle 8.2 on JDK 21. Else it is "" and the default stands.
func GradleJDK(n Need, groovy bool, jdk string) string {
	if groovy && jdk == "21" && compareVersions(n.Version, gradleGroovy21) < 0 {
		return "17"
	}
	return ""
}
