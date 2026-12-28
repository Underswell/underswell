package tdd

import (
	"slices"
	"strings"
)

// profileInputProblems are the create-time rules of a new profile's task input (rule 7
// (a) to (d), G5), after Input.check: (a) the required test's package is, or is a directory holding, a test path;
// (b) no implementation entry is, lies under, or holds a named test's package;
// (c) every test path is a file the profile's testFile accepts, never a directory prefix; (d) no entry matches a
// control pattern. Rule (e) and each profile's testFile and patterns are the profile's own parts.
func profileInputProblems(in Input, testFile func(string) bool, control []string) []string {
	var ps problems
	pkg := packageOf(in.RequiredTest)
	if !slices.ContainsFunc(in.TestPaths, func(tp string) bool { return tp == pkg || strings.HasPrefix(tp, pkg+"/") }) {
		ps.add("the required test's package %q is not, and does not hold, a test path", pkg)
	}
	var packages []string
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if p := packageOf(name); p != "" && !slices.Contains(packages, p) {
			packages = append(packages, p)
		}
	}
	for _, e := range in.Implementation {
		for _, p := range packages {
			if e == p || strings.HasPrefix(e, p+"/") || strings.HasSuffix(e, "/") && strings.HasPrefix(p, e) {
				ps.add("implementation path %q overlaps the test package %q", e, p)
			}
		}
	}
	for _, tp := range in.TestPaths {
		if strings.HasSuffix(tp, "/") || !testFile(tp) {
			ps.add("test path %q is not a test file of this profile", tp)
		}
	}
	for _, e := range append(slices.Clone(in.TestPaths), in.Implementation...) {
		for _, c := range control {
			if controlMatch(c, e) {
				ps.add("path %q names a control file (%s)", e, c)
				break
			}
		}
	}
	return ps
}
