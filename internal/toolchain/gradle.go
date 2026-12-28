package toolchain

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	gradleForm      = regexp.MustCompile("JavaLanguageVersion[.]of[(]|jvmToolchain[(]|(?:source|target)Compatibility *=")
	gradleToolchain = regexp.MustCompile("^(?:JavaLanguageVersion[.]of|jvmToolchain)[(] *['" + dq + "]?([0-9]+)['" + dq + "]? *[)]")
	gradleRelease   = regexp.MustCompile("^(?:source|target)Compatibility *= *(?:JavaVersion[.]VERSION_([0-9_]+)|JavaVersion[.]toVersion[(] *['" + dq + "]?([0-9.]+)['" + dq + "]? *[)]|['" + dq + "]?([0-9.]+)['" + dq + "]?)")
)

// readGradleScript reads the JDK a build script asks for: a toolchain's JavaLanguageVersion.of(N) or jvmToolchain(N),
// exactly that JDK, and sourceCompatibility or targetCompatibility, at least that JDK. These forms with anything but
// a written number (a variable, a version catalog, a call) are refused: Underswell does not guess.
func readGradleScript(file string, data []byte) ([]Declared, error) {
	var out []Declared
	for _, f := range gradleForm.FindAllIndex(data, -1) {
		rest, line := data[f[0]:], lineAt(data, f[0])
		if m := gradleToolchain.FindSubmatch(rest); m != nil {
			out = append(out, Declared{"jvm", "jdk-toolchain", string(m[1]), file, line})
		} else if m := gradleRelease.FindSubmatch(rest); m != nil {
			v := strings.ReplaceAll(string(m[1]), "_", ".") + string(m[2]) + string(m[3])
			out = append(out, Declared{"jvm", "jdk", v, file, line})
		} else {
			text, _, _ := bytes.Cut(rest, []byte(nl))
			return nil, &Refusal{"the JDK of " + strings.TrimSpace(string(text)), file, line, "only a written version number is read; a variable, a version catalog or a call is not evaluated"}
		}
	}
	return out, nil
}
