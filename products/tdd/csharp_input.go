package tdd

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"
)

// The C# task input (rules 7 and 8): the same task-fixed input as DecodeInput, with the language "csharp"; every named
// test's package is a test project directory (its base name ends is a test project's, csharpProject, the TRX decoder's
// package; a baseline test may also be one of a test project at the repository root, whose package is its project
// file's name); every test path is a .cs file inside such a directory; and G5's rules with the C# control files:
// solutions, projects, MSBuild props and targets (Directory.Build.* included), central package versions, SDK pinning,
// NuGet configuration and lock files (packages.lock.json and packages.<project>.lock.json), run settings, the test
// platform and xUnit runner configurations, user project files MSBuild imports (.user), other project kinds and shared
// projects, and analyzer configurations.
var csharpControl = []string{"*.csproj", "*.fsproj", "*.globalconfig", "*.lock.json", "*.proj", "*.projitems", "*.props",
	"*.runsettings", "*.shproj", "*.sln", "*.slnf", "*.slnx", "*.targets", "*.user", "*.vbproj", "*.xunit.runner.json",
	".editorconfig", ".globalconfig", "Directory.Build.rsp", "NuGet.Config", "NuGet.config", "global.json", "nuget.config",
	"packages.config", "runtimeconfig.template.json", "testconfig.json", "xunit.runner.json"}

// csharpTestName matches the base name of a test project folder: its last word is Test, Tests, Spec or Specs, or it
// ends in .test or .tests. Contest and Latest only end in the same letters.
var csharpTestName = regexp.MustCompile("(Tests?|Specs?)$|[.]tests?$")

// csharpProject is the one definition of a C# test project folder; the input, the test paths and the expected reports
// all ask it. The planner's row in products/planner says the same in words.
func csharpProject(dir string) bool {
	return csharpTestName.MatchString(path.Base(dir)) && !strings.HasSuffix(dir, "/")
}

// csharpRootUnit says whether unit is a test project at the repository root: its tests have the project file's name as
// their package, which no folder can have beside it, and the name rule reads that name without .csproj.
func csharpRootUnit(unit string) bool {
	ext := path.Ext(unit)
	return !strings.Contains(unit, "/") && strings.EqualFold(ext, ".csproj") && csharpProject(strings.TrimSuffix(unit, ext))
}

// csharpTestProject says whether the project file p is a test project.
func csharpTestProject(p string) bool {
	if path.Dir(p) == "." {
		return csharpRootUnit(p)
	}
	return csharpProject(path.Dir(p))
}

// csharpTestFile accepts a .cs file whose path holds a test project directory.
func csharpTestFile(p string) bool {
	if !strings.HasSuffix(p, ".cs") {
		return false
	}
	for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
		if csharpProject(d) {
			return true
		}
	}
	return false
}

type csharpInput Input

func (in csharpInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != "csharp" {
		ps.add("language must be csharp")
	}
	Input(in).check(&ps)
	for i, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		// a root project holds no test path, so it can give a baseline test only
		if !csharpProject(packageOf(name)) && (i == 0 || !csharpRootUnit(packageOf(name))) {
			ps.add("test %q must sit in a test project directory: its base name ends in the word Test, Tests, Spec or Specs (Semver.Test, Foo.UnitTests, FooTests) or in .test or .tests; Facts.X and UnitTest.X do not", name)
		}
	}
	ps = append(ps, profileInputProblems(Input(in), csharpTestFile, csharpControl)...)
	return ps.err()
}

// DecodeCSharpInput reads the task input of a C# TDD task strictly.
func DecodeCSharpInput(raw []byte) (Input, error) {
	in, err := decode[csharpInput](KindTaskInput, raw)
	return Input(in), err
}
