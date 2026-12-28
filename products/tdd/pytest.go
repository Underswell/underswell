package tdd

import (
	"fmt"
	"slices"
	"strings"
)

// pytest (M0 Python of 2026-12-06): a --junitxml report of the xunit1 family, read by DecodeJUnit, to the neutral
// model. The file is each case's file attribute; titles are the classes after the file's module in classname
// (tests.test_a.TestB gives TestB), then the function, with a parametrize id split off as its own title (f[a - b] gives
// f, [a - b]). A failure is failed only when its message is AssertionError or starts with "AssertionError: ", "assert "
// or "Failed: DID NOT RAISE " (rule 10; pytest.warns is never Red: a crash inside its block gives the same DID NOT WARN
// message); any other failure (a missing function's AttributeError, pytest.fail) and every error (an import or
// collection failure) is errored, so its file fails and it is never a Red. A case whose classname does not start with
// its file's module is read from the property of the collecting file (pytest_collected.go); without one it fails its
// file.

var pytestRed = []string{"AssertionError: ", "assert ", "Failed: DID NOT RAISE "}

// pytestAssertion reports whether a failure's message is an assertion failure under rule 10.
func pytestAssertion(message string) bool {
	return message == "AssertionError" || slices.ContainsFunc(pytestRed, func(p string) bool { return strings.HasPrefix(message, p) })
}

// pytestCase is one JUnit case of a pytest report in the neutral model.
func pytestCase(c JUnitCase, titles []string) VitestCase {
	out := VitestCase{Titles: titles, Status: c.Status}
	if c.Status == "failed" && !pytestAssertion(c.Message) {
		out.Status = "errored"
	}
	if out.Status == "failed" || out.Status == "errored" {
		out.Failures = []string{c.Message}
	}
	return out
}

// PytestFiles maps one pytest report to the files of its cases, in path order. runFolder, when given, is the folder the
// tests ran in: a file a property names counts only under it.
func PytestFiles(raw []byte, runFolder ...string) ([]VitestFile, error) {
	cases, err := DecodeJUnit(raw)
	if err != nil {
		return nil, err
	}
	collected, root := pytestCollected(raw), pytestRunFolder(runFolder)
	byPath := map[string]*VitestFile{}
	var paths []string
	for i, c := range cases {
		path, titles, ok := pytestPlace(c, collected[i], root)
		if !ok {
			path = c.File
		}
		f := byPath[path]
		if f == nil {
			f = &VitestFile{Path: path}
			byPath[path] = f
			paths = append(paths, path)
		}
		if !ok {
			f.Error = fmt.Sprintf("the case %q of class %q does not name its file %q", c.Name, c.ClassName, c.File)
			continue
		}
		f.Cases = append(f.Cases, pytestCase(c, titles))
	}
	slices.Sort(paths)
	out := make([]VitestFile, 0, len(paths))
	for _, p := range paths {
		out = append(out, *byPath[p])
	}
	return out, nil
}
