package toolchain

import (
	"bytes"
	"regexp"
)

var (
	pomProperty    = regexp.MustCompile("<([A-Za-z0-9._-]+)>([^<]*)</")
	pomRelease     = regexp.MustCompile("<(maven[.]compiler[.](?:release|source|target)|java[.]version)>([^<]*)</")
	compilerPlugin = regexp.MustCompile("<artifactId>maven-compiler-plugin</artifactId>")
	pomPlugin      = regexp.MustCompile("<(?:release|source|target)>([^<]*)</")
	pomRef         = regexp.MustCompile("^[$][{]([^}]+)[}]$")
)

// readPOM reads the JDK release the compiler gets: the properties maven.compiler.release, source and target and
// java.version, and release, source and target in maven-compiler-plugin's configuration. A value naming a property
// that this pom's properties do not define is refused: a parent pom is not read.
func readPOM(file string, data []byte) ([]Declared, error) {
	props := map[string]string{}
	if a, b := bytes.Index(data, []byte("<properties>")), bytes.Index(data, []byte("</properties>")); 0 <= a && a < b {
		for _, m := range pomProperty.FindAllSubmatch(data[a:b], -1) {
			props[string(m[1])] = string(m[2])
		}
	}
	var out []Declared
	for _, m := range pomRelease.FindAllSubmatchIndex(data, -1) {
		out = append(out, Declared{"jvm", "jdk", string(data[m[4]:m[5]]), file, lineAt(data, m[0])})
	}
	for _, p := range compilerPlugin.FindAllIndex(data, -1) {
		a, b := max(bytes.LastIndex(data[:p[0]], []byte("<plugin>")), 0), bytes.Index(data[p[0]:], []byte("</plugin>"))
		for _, m := range pomPlugin.FindAllSubmatchIndex(data[a:p[0]+max(b, 0)], -1) {
			out = append(out, Declared{"jvm", "jdk", string(data[a+m[2] : a+m[3]]), file, lineAt(data, a+m[0])})
		}
	}
	for i, d := range out {
		if r := pomRef.FindStringSubmatch(d.Value); r != nil {
			v, ok := props[r[1]]
			if !ok || pomRef.MatchString(v) {
				return nil, &Refusal{"the JDK release " + d.Value, file, d.Line, "it names a property this pom does not define as a value (a parent pom is not read)"}
			}
			out[i].Value = v
		}
	}
	return out, nil
}
