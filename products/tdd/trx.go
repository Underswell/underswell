package tdd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// TRX (M0 C# of 2026-12-06): one VSTest TRX report to the neutral model. Each UnitTestResult joins its UnitTest by
// testId. The package is the directory (at the repository root, the file name) of the one test project .csproj of
// projects that alone bears the test assembly's name (observerOneProject; storage's base name, lower-cased by VSTest)
// without regard to case; titles are the class's last segment split at "+" (nested classes), then the method, with a
// Theory row's arguments taken from testName (a DisplayName gives the method alone, so its rows are one test). Results
// that share one testId are rows of one test: the method alone; the join of one name (joined_cases.go) gives the worst
// row, and says skipped too when a row of a failed test did not run. Passed, Failed (witness: the message), NotExecuted
// and Inconclusive (skipped) are kept; any other outcome is errored.

type trxResult struct{ id, testName, outcome, message string }

type trxTest struct{ storage, className, name string }

var trxOutcomes = map[string]string{"Passed": "passed", "Failed": "failed", "NotExecuted": "skipped", "Inconclusive": "skipped"}

// trxPlaces is the one path of each result element; trxChildren, the one element a list may hold. Anything else (MSTest's
// InnerResults or aggregations, a nested run, an unknown wrapper) fails the report.
var trxPlaces = map[string]string{"TestRun": "TestRun", "UnitTestResult": "TestRun/Results/UnitTestResult",
	"UnitTest": "TestRun/TestDefinitions/UnitTest", "InnerResults": "", "TestResultAggregation": ""}

var trxChildren = map[string]string{"TestRun/Results": "UnitTestResult", "TestRun/TestDefinitions": "UnitTest"}

// trxRunMessage reports whether a run message is xUnit's line for one failed or skipped test, the only ones the M0 runs
// wrote; any other (a run aborted when the test host crashed, an xUnit catastrophic failure) fails the report (delta
// D-1 and D-2).
func trxRunMessage(text string) bool {
	return strings.HasPrefix(text, "[xUnit.net ") && (strings.HasSuffix(text, " [FAIL]") || strings.HasSuffix(text, " [SKIP]"))
}

func trxAttr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// trxRead collects a report's results and definitions.
func trxRead(raw []byte) ([]trxResult, map[string]trxTest, error) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var results []trxResult
	tests := map[string]trxTest{}
	var stack, runInfos []string
	unit, ended := "", false
	for {
		tok, err := d.Token()
		if err == io.EOF && ended {
			for _, text := range runInfos {
				if !trxRunMessage(text) {
					return nil, nil, fmt.Errorf("the TRX run reports %q", text)
				}
			}
			return results, tests, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("the TRX report does not parse: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			parent := strings.Join(stack, "/")
			where := strings.Join(append(stack, t.Name.Local), "/")
			if place, named := trxPlaces[t.Name.Local]; named && place != where || trxChildren[parent] != "" && trxChildren[parent] != t.Name.Local {
				return nil, nil, fmt.Errorf("the TRX report has <%s> inside %s", t.Name.Local, parent)
			}
			switch where {
			case "TestRun/ResultSummary/RunInfos/RunInfo":
				runInfos = append(runInfos, "")
			case "TestRun":
				if ended {
					return nil, nil, fmt.Errorf("the TRX report has a second root")
				}
			case "TestRun/Results/UnitTestResult":
				results = append(results, trxResult{id: trxAttr(t, "testId"), testName: trxAttr(t, "testName"), outcome: trxAttr(t, "outcome")})
			case "TestRun/TestDefinitions/UnitTest":
				unit = trxAttr(t, "id")
				if _, dup := tests[unit]; dup || unit == "" {
					return nil, nil, fmt.Errorf("the TRX report defines test %q twice or without an id", unit)
				}
				tests[unit] = trxTest{storage: trxAttr(t, "storage")}
			case "TestRun/TestDefinitions/UnitTest/TestMethod":
				tests[unit] = trxTest{storage: tests[unit].storage, className: trxAttr(t, "className"), name: trxAttr(t, "name")}
			}
			if len(stack) == 0 && t.Name.Local != "TestRun" {
				return nil, nil, fmt.Errorf("the TRX report's root is <%s>", t.Name.Local)
			}
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			ended = len(stack) == 0
		case xml.CharData:
			if where := strings.Join(stack, "/"); where == "TestRun/Results/UnitTestResult/Output/ErrorInfo/Message" {
				results[len(results)-1].message += string(t)
			} else if where == "TestRun/ResultSummary/RunInfos/RunInfo/Text" {
				runInfos[len(runInfos)-1] += string(t)
			} else if len(stack) == 0 && len(bytes.TrimSpace(bytes.TrimPrefix(t, []byte(string(rune(0xfeff)))))) > 0 {
				return nil, nil, fmt.Errorf("the TRX report has text outside its root")
			}
		}
	}
}

// trxRows counts the results of each testId.
func trxRows(results []trxResult) map[string]int {
	rows := map[string]int{}
	for _, r := range results {
		rows[r.id]++
	}
	return rows
}

// TRXFiles maps one TRX report to the neutral model; projects are the repository paths of the run's .csproj files.
// Recorded limit: the same method name in two namespaces of one project gives one recorded name.
func TRXFiles(raw []byte, projects []string) ([]VitestFile, error) {
	results, tests, err := trxRead(raw)
	if err != nil {
		return nil, err
	}
	byPath := map[string]*VitestFile{}
	rows := trxRows(results)
	_, named, _ := observerNamed(projects)
	for _, r := range results {
		test, ok := tests[r.id]
		if !ok {
			return nil, fmt.Errorf("the TRX result %q has no definition", r.id)
		}
		assembly := strings.TrimSuffix(path.Base(test.storage), ".dll")
		project, one := observerOneProject(named, assembly)
		pkg := "assembly " + assembly
		if one {
			pkg = path.Dir(project)
			if pkg == "." {
				pkg = path.Base(project)
			}
		}
		f := byPath[pkg]
		if f == nil {
			f = &VitestFile{Path: pkg}
			byPath[pkg] = f
		}
		if !one {
			name := strings.ToLower(assembly)
			_, n := observerMatches(named, assembly)
			f.Error = fmt.Sprintf("the test assembly %s matches %d test projects", assembly, n)
			if len(named[name]) > n {
				f.Error += " among the C# projects of that name, " + strings.Join(named[name], ", ")
			}
			continue
		}
		if csharpRootUnit(pkg) && !testPattern.MatchString(pkg+".Test") {
			f.Error = "the root test project " + pkg + " gives no test name a task takes: a name starts with no dot and holds no white space"
			continue
		}
		class := test.className[strings.LastIndex(test.className, ".")+1:]
		title := test.name
		if rest, ok := strings.CutPrefix(r.testName, test.className+"."+test.name); ok && rows[r.id] == 1 && strings.HasPrefix(rest, "(") {
			title += rest
		}
		c := VitestCase{Titles: append(strings.Split(class, "+"), title), Status: trxOutcomes[r.outcome]}
		switch c.Status {
		case "":
			c.Status, c.Failures = "errored", []string{"outcome " + r.outcome + ": " + strings.TrimSpace(r.message)}
		case "failed":
			if m := strings.TrimSpace(r.message); m != "" {
				c.Failures = []string{m}
			}
		}
		f.Cases = append(f.Cases, c)
	}
	var out []VitestFile
	for _, f := range byPath {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b VitestFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
