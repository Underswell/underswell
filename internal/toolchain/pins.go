package toolchain

import "strings"

// readJavaVersion reads the first line of .java-version, a JDK pin.
func readJavaVersion(file string, data []byte) ([]Declared, error) {
	for i, l := range strings.Split(string(data), nl) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return []Declared{{"jvm", "jdk-pin", l, file, i + 1}}, nil
		}
	}
	return nil, nil
}

// readSDKMANRC reads .sdkmanrc's java (a JDK pin), maven and gradle.
func readSDKMANRC(file string, data []byte) ([]Declared, error) {
	var out []Declared
	for _, p := range properties(data) {
		if what := map[string]string{"java": "jdk-pin", "maven": "maven", "gradle": "gradle"}[p.key]; what != "" {
			out = append(out, Declared{"jvm", what, p.value, file, p.line})
		}
	}
	return out, nil
}
