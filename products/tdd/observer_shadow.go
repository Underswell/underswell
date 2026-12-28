package tdd

import (
	"slices"
	"strings"
)

// surefireShadows lists the classes the build compiled under target/classes or target/test-classes (of any module) into
// a package root of the runner (rule 8): a source whose package line is not its folder passes the path rules and its
// class loads ahead of the runner's own jar. The roots are the folders of the format's control table, with Kotlin's own
// library root kotlin/ in place of its two source-root forms.
func surefireShadows(format string, tree []string) []string {
	table, roots := mavenControl, []string(nil)
	if format == "surefire-kotlin" {
		table, roots = kotlinControl, []string{"kotlin/"}
	}
	for _, e := range table {
		if strings.HasSuffix(e, "/") && e != ".mvn/" && e != "META-INF/services/" && e != "java/kotlin/" && e != "kotlin/kotlin/" {
			roots = append(roots, e)
		}
	}
	return shadowsUnder(tree, []string{"target/classes/", "target/test-classes/"}, roots)
}

// gradleShadows is surefireShadows for a Gradle build: the classes under build/classes/<language>/<source set>/ and
// build/resources/<source set>/ of any module, against the roots of the Gradle control table.
func gradleShadows(format string, tree []string) []string {
	table, roots := gradleControl, []string(nil)
	if format == "surefire-kotlin" {
		table, roots = gradleKotlinControl, []string{"kotlin/"}
	}
	for _, e := range table {
		switch e {
		case ".gradle/", "/gradle/", "META-INF/services/", "build-logic/", "buildSrc/", "gradle/dependency-locks/", "gradle/wrapper/", "java/kotlin/", "kotlin/kotlin/":
		default:
			if strings.HasSuffix(e, "/") {
				roots = append(roots, e)
			}
		}
	}
	// Every assertion class a run accepts by name is guarded too (java.* cannot be defined by a project), so the accepted list
	// and the roots cannot drift apart.
	for _, class := range gradleAssertions {
		file := strings.ReplaceAll(class, ".", "/") + "."
		if !strings.HasPrefix(class, "java.") && !slices.ContainsFunc(roots, func(r string) bool { return strings.HasPrefix(file, r) }) {
			roots = append(roots, file)
		}
	}
	var dirs []string
	for _, set := range []string{"main", "test"} {
		dirs = append(dirs, "build/classes/java/"+set+"/", "build/classes/kotlin/"+set+"/", "build/resources/"+set+"/")
	}
	return shadowsUnder(tree, dirs, roots)
}

// shadowsUnder lists the classes of tree that lie in a root's package under one of the output directories dirs.
func shadowsUnder(tree, dirs, roots []string) []string {
	var out []string
	for _, f := range tree {
		for _, dir := range dirs {
			i := strings.Index("/"+f, "/"+dir)
			if i < 0 || !strings.HasSuffix(f, ".class") {
				continue
			}
			for _, r := range roots {
				if strings.HasPrefix(f[i+len(dir):], r) {
					out = append(out, f)
				}
			}
		}
	}
	return out
}
