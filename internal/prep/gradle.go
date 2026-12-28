package prep

import _ "embed"

// resolveScript is the init script of the Gradle recipe: a task uwResolveAll in every project resolves its resolvable
// configurations and build script classpaths, and prints one line per configuration.
//
//go:embed uw-resolve.init.gradle.kts
var resolveScript string

// Gradle is the Gradle recipe: the init script's task, the daemon off, no JDK download, the Kotlin compiler
// in-process, into GRADLE_USER_HOME=/out/gh. The cache keeps caches/modules-2 only, without its lock files and
// gc.properties (spike change 8: the rest is useless offline, and part of it unreadable to other users).
func Gradle() Recipe {
	return Recipe{Version: "gradle-2", Env: []string{"HOME=/tmp", "JAVA_HOME=/opt/uw/jdk", "GRADLE_USER_HOME=/out/gh"},
		Argv: []string{"/opt/uw/gradle/bin/gradle", "--no-daemon", "--no-configuration-cache", "--console=plain",
			"-I", "/tmp/uw/uw-resolve.init.gradle.kts", "-Dhttps.proxyHost=proxy", "-Dhttps.proxyPort=3128",
			"-Dorg.gradle.java.installations.auto-download=false", "-Pkotlin.compiler.execution.strategy=in-process", "uwResolveAll"},
		Files: []BundleFile{{"/tmp/uw/uw-resolve.init.gradle.kts", resolveScript}},
		Hosts: []string{"plugins.gradle.org:443", "plugins-artifacts.gradle.org:443", "repo.maven.apache.org:443"},
		Keep:  []string{"gh/caches/modules-2"}, Dirs: []string{"gh/caches/modules-2"}, Drop: []string{".lock", "/gc.properties"}}
}
