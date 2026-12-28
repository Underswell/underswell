package tdd

import (
	"encoding/json"
	"strings"
)

// The Swift task input: the same task-fixed input as DecodeInput, with the language "swift"; every named test's package
// is the file ID of one of the test paths ("Target/File.swift", the package of the reading of a Swift run), and every
// test path is a .swift file under Tests/<Target>/ with a file ID of its own; no implementation entry lies in Tests/;
// no path starts with a name the job reserves or is a control file (the manifest, the lock file, the plugins
// directory); and no two paths are one on a case-insensitive volume. Dependencies, XCTest, package plugins and macros
// are source rules of the archive (CheckSwiftScope). There is no quoted form of this input.
type swiftInput Input

func (in swiftInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != "swift" {
		ps.add("language must be swift")
	}
	Input(in).check(&ps)
	pathOf := map[string]string{}
	for _, tp := range in.TestPaths {
		if id, ok := swiftFileID(tp); ok {
			if pathOf[id] != "" {
				ps.add("test paths %q and %q have the one file ID %s", pathOf[id], tp, id)
			}
			pathOf[id] = tp
		}
	}
	derived := Input(in) // the names with their package as the test path, for the rules every profile has
	rename := func(name string) string {
		pkg := packageOf(name)
		if pathOf[pkg] == "" {
			ps.add("test %q must sit in the file ID of a test path (Target/File.swift)", name)
			return name
		}
		return pathOf[pkg] + name[len(pkg):]
	}
	derived.RequiredTest = rename(in.RequiredTest)
	derived.BaselineTests = nil
	for _, b := range in.BaselineTests {
		derived.BaselineTests = append(derived.BaselineTests, rename(b))
	}
	for _, entry := range in.Implementation {
		if entry == "Tests" || strings.HasPrefix(entry, "Tests/") {
			ps.add("implementation path %q lies in the Tests directory", entry)
		}
	}
	all := append(append([]string{}, in.TestPaths...), in.Implementation...)
	for _, p := range all {
		if r := swiftReserved(p); r != "" {
			ps.add("path %q starts with the reserved name %s", p, r)
		}
	}
	if a, b := swiftFold(all); a != "" {
		ps.add("paths %q and %q are one on a case-insensitive volume", a, b)
	}
	ps = append(ps, profileInputProblems(derived, swiftTestFile, swiftControl)...)
	return ps.err()
}

// DecodeSwiftInput reads the task input of a Swift TDD task strictly.
func DecodeSwiftInput(raw []byte) (Input, error) {
	in, err := decode[swiftInput](KindTaskInput, raw)
	return Input(in), err
}
