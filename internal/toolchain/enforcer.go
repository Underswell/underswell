package toolchain

import (
	"bytes"
	"regexp"
	"strings"
)

var enforcerVersion = regexp.MustCompile("<version>([^<]*)</version>")

// readPOMTools reads a pom: the JDK release its compiler gets (readPOM), and the Maven version range of every
// maven-enforcer-plugin requireMavenVersion rule. A range naming a property is refused: write the range.
func readPOMTools(file string, data []byte) ([]Declared, error) {
	out, err := readPOM(file, data)
	if err != nil {
		return nil, err
	}
	for i := 0; ; {
		a := bytes.Index(data[i:], []byte("<requireMavenVersion>"))
		if a < 0 {
			return out, nil
		}
		a += i
		b := bytes.Index(data[a:], []byte("</requireMavenVersion>"))
		if b < 0 {
			b = len(data) - a
		}
		if m := enforcerVersion.FindSubmatchIndex(data[a : a+b]); m != nil {
			v, line := strings.TrimSpace(string(data[a+m[2]:a+m[3]])), lineAt(data, a+m[0])
			if strings.Contains(v, "${") {
				return nil, &Refusal{"the Maven range " + v, file, line, "a property is not resolved here; write the range"}
			}
			out = append(out, Declared{"jvm", "maven-range", v, file, line})
		}
		i = a + b
	}
}
