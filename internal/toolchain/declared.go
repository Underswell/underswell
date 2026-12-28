// Package toolchain reads the toolchain and build-tool versions a project declares in its own files, as text, without
// running any project code (dynamic sandbox; design dyn-sandbox section 3.1).
package toolchain

import (
	"bytes"
	"fmt"
	"path"
	"slices"
)

// nl is the newline and dq the double quote.
const (
	nl = string(rune(10))
	dq = string(rune(34))
)

// Declared is one version a project file declares, as written, and the file and 1-based line that declare it.
type Declared struct {
	Ecosystem string // dotnet, jvm or python
	What      string // what the value names, such as sdk, target-framework, jdk, maven, gradle or python
	Value     string
	File      string
	Line      int
}

// Refusal is a named refusal in the form: what the project asks for, the file and line that ask for it, and why it
// is refused. It is given at create time, before any model token is spent.
type Refusal struct {
	What string
	File string
	Line int
	Why  string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("%s (%s:%d): %s", r.What, r.File, r.Line, r.Why)
}

// reader reads one kind of file; match is given the path's last element.
type reader struct {
	match func(name string) bool
	read  func(file string, data []byte) ([]Declared, error)
}

// readers are tried in order: the first that matches reads the file.
var readers = []reader{
	{named("global.json"), readGlobalJSON},
	{isMSBuild, readTargetFrameworks},
	{named("pom.xml"), readPOMTools},
	{named("maven-wrapper.properties"), readWrapper("maven", mavenDist)},
	{named("gradle-wrapper.properties"), readWrapper("gradle", gradleDist)},
	{named(".java-version"), readJavaVersion},
	{named(".sdkmanrc"), readSDKMANRC},
	{named("build.gradle", "build.gradle.kts"), readGradleScript},
	{isPython, readPython},
}

// Read gives the versions the file at the repository path file declares, and nothing for a file no reader takes. A
// file that declares a version in a form Underswell cannot read gives a *Refusal, never a guess.
func Read(file string, data []byte) ([]Declared, error) {
	for _, r := range readers {
		if r.match(path.Base(file)) {
			return r.read(file, data)
		}
	}
	return nil, nil
}

// named matches the given file names exactly.
func named(names ...string) func(string) bool {
	return func(name string) bool { return slices.Contains(names, name) }
}

// at is where d is declared, file:line.
func (d Declared) at() string {
	return fmt.Sprintf("%s:%d", d.File, d.Line)
}

// lineAt is the 1-based line of data's byte offset i.
func lineAt(data []byte, i int) int {
	return bytes.Count(data[:i], []byte(nl)) + 1
}
