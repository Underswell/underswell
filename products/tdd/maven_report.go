package tdd

import (
	"fmt"
	"regexp"
	"strings"
)

// MavenFiles maps the Surefire reports of a Maven run to the neutral model (Kotlin): reports maps each report's name
// (TEST-<class>.xml) to its bytes. A case's package is the test file <root><outer class path><ext> (src/test/java/ and
// .java; src/test/kotlin/ and .kt, by name, unless a run finds the declaring file, jvmFinder); its titles are the
// nested classes after "$", then the method, with a trailing "()" dropped. The class comes from the report's base name,
// so the driver may key reports by relative path; two reports of one class in one module fail that class's file. A
// report under <module>/target/surefire-reports/ gives the files of that module, <module>/<root>..., so two modules
// never share a file. A report that does not decode fails the file of its class.
func MavenFiles(reports map[string][]byte, root, ext string) []VitestFile {
	places := jvmPlaces{files: map[string]*VitestFile{}, root: root, ext: ext}
	files, _ := jvmFiles(reports, "target/surefire-reports/", false, places) // no locate, so no error
	return files
}

var mavenClass = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*([.][A-Za-z_][A-Za-z0-9_]*)*([$][A-Za-z0-9_]+)*$")

// mavenPath is the test file of a JVM class name: the outer class's path under root, with ext.
func mavenPath(class, root, ext string) (string, error) {
	if !mavenClass.MatchString(class) {
		return "", fmt.Errorf("class name %q is not a JVM class name", class)
	}
	outer, _, _ := strings.Cut(class, "$")
	return root + strings.ReplaceAll(outer, ".", "/") + ext, nil
}
