package toolchain

import (
	"regexp"
	"strings"
)

// prop is one key=value line of a properties file; the value loses its backslashes (a properties file writes the
// colon of a URL as an escape).
type prop struct {
	key, value string
	line       int
}

func properties(data []byte) []prop {
	var out []prop
	for i, l := range strings.Split(string(data), nl) {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if ok && !strings.HasPrefix(k, "#") && !strings.HasPrefix(k, "!") {
			out = append(out, prop{strings.TrimSpace(k), strings.ReplaceAll(strings.TrimSpace(v), string(rune(92)), ""), i + 1})
		}
	}
	return out
}

var (
	mavenDist  = regexp.MustCompile("apache-maven-([0-9][0-9A-Za-z.-]*)-bin[.](?:zip|tar[.]gz)$")
	gradleDist = regexp.MustCompile("gradle-([0-9][0-9A-Za-z.-]*)-(?:bin|all)[.]zip$")
)

// readWrapper reads a Maven or Gradle wrapper's properties: the version of tool in distributionUrl and its archive
// kind (such as bin.zip; the project's checksum names those bytes), and distributionSha256Sum.
func readWrapper(tool string, dist *regexp.Regexp) func(string, []byte) ([]Declared, error) {
	return func(file string, data []byte) ([]Declared, error) {
		var out []Declared
		for _, p := range properties(data) {
			switch p.key {
			case "distributionUrl":
				m := dist.FindStringSubmatch(p.value)
				if m == nil {
					return nil, &Refusal{"the " + tool + " distribution " + p.value, file, p.line, "its URL names no " + tool + " version Underswell reads"}
				}
				archive := m[0][strings.Index(m[0], m[1])+len(m[1])+1:]
				out = append(out, Declared{"jvm", tool, m[1], file, p.line}, Declared{"jvm", tool + "-archive", archive, file, p.line})
			case "distributionSha256Sum":
				out = append(out, Declared{"jvm", tool + "-sha256", p.value, file, p.line})
			}
		}
		return out, nil
	}
}
