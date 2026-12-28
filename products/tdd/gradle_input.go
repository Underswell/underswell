package tdd

// The Gradle observers' task inputs: the Java and Kotlin inputs of Maven (maven_input.go) with the Gradle control files
// in place of Maven's: the same task-fixed input, test roots src/test/java/ and src/test/kotlin/, test files by
// Surefire's default names (a narrower set than Gradle runs, so a test is never named that the observer's reports
// cannot match). The tables hold the runner roots of rule 8 (images/sandbox/java/test-roots.txt,
// kotlin/test-roots.txt). The Java and Kotlin profiles name these as their Gradle variant.
var (
	gradleControl = []string{
		"*.class", "*.gradle", "*.gradle.kts", "*.jar", "*.versions.toml", ".gradle/", "/gradle/", "META-INF/services/",
		"build-logic/", "buildSrc/", "buildscript-gradle.lockfile", "gradle-wrapper.properties", "gradle.lockfile",
		"gradle.properties", "gradle/dependency-locks/", "gradle/wrapper/", "gradlew", "gradlew.bat",
		"junit-platform.properties", "org/apiguardian/api/", "org/gradle/api/internal/tasks/testing/", "org/junit/jupiter/api/",
		"org/junit/jupiter/engine/", "org/junit/jupiter/params/", "org/junit/platform/commons/", "org/junit/platform/engine/",
		"org/junit/platform/launcher/", "org/opentest4j/", "settings-gradle.lockfile", "verification-keyring.gpg",
		"verification-keyring.keys", "verification-metadata.xml",
	}
	gradleKotlinControl = []string{
		"*.class", "*.gradle", "*.jar", "*.kts", "*.versions.toml", ".gradle/", "/gradle/", "META-INF/services/", "build-logic/",
		"buildSrc/", "buildscript-gradle.lockfile", "gradle-wrapper.properties", "gradle.lockfile", "gradle.properties",
		"gradle/dependency-locks/", "gradle/wrapper/", "gradlew", "gradlew.bat", "java/kotlin/", "junit-platform.properties",
		"kotlin/kotlin/", "org/apiguardian/api/", "org/gradle/api/internal/tasks/testing/", "org/intellij/", "org/jetbrains/",
		"org/junit/jupiter/api/", "org/junit/jupiter/engine/", "org/junit/jupiter/params/", "org/junit/platform/commons/",
		"org/junit/platform/engine/", "org/junit/platform/launcher/", "org/opentest4j/", "settings-gradle.lockfile",
		"verification-keyring.gpg", "verification-keyring.keys", "verification-metadata.xml",
	}
)

type javaGradleInput Input

func (in javaGradleInput) validate() error {
	return mavenValidate(Input(in), "java", "src/test/java/", ".java", gradleControl)
}

type kotlinGradleInput Input

func (in kotlinGradleInput) validate() error {
	return mavenValidate(Input(in), "kotlin", "src/test/kotlin/", ".kt", gradleKotlinControl)
}

// DecodeJavaGradleInput reads the task input of a Java task on Gradle strictly.
func DecodeJavaGradleInput(raw []byte) (Input, error) {
	in, err := decode[javaGradleInput](KindTaskInput, raw)
	return Input(in), err
}

// DecodeKotlinGradleInput reads the task input of a Kotlin task on Gradle strictly.
func DecodeKotlinGradleInput(raw []byte) (Input, error) {
	in, err := decode[kotlinGradleInput](KindTaskInput, raw)
	return Input(in), err
}
