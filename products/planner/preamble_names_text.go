package planner

import (
	"slices"
	"strconv"
	"strings"

	"underswell/products/tdd"
)

// testNameRule is the rule shared by the forms of testNameForms, after its first sentence: the advice is for the new required test; a
// baseline test keeps its recorded name, whatever its form (gates.go matches it by that name).
const testNameRule = " Except for go it is the test file path (csharp: test project directory), .Test, then the name parts joined by /, bytes other than A-Z, a-z, 0-9 and _ of a part as % and two uppercase hex digits (space %20, / %2F). Make the new required test one plain function or method: not parameterized, no subtest, not in a nested class or module. A baseline test keeps the exact name the reports of the project give it (subtest, case or nested name included). If the goal changes what an existing test asserts, edit that test and the code in one quoted entry (angular has none), or drop that point and say so. Never write module.function or class.method. Examples show a new required test; their limits are for open-tdd entries."

// TestNames is the line of the preamble that shows, for each language, a valid required test with its test path.
func TestNames() string {
	var parts, controls []string
	for _, f := range testNameForms {
		language := f.Language
		if language == "" {
			language = "go"
		}
		parts = append(parts, language+": '"+f.Test+"' in '"+f.TestPath+"' ("+f.How+").")
		if f.Control != "" && !slices.Contains(controls, f.Control) {
			controls = append(controls, f.Control)
		}
	}
	line := "Test names: required_test and each of baseline_tests is the name the test runner records, at most " + strconv.Itoa(tdd.MaxNameBytes) + " bytes as written: keep it short." +
		testNameRule + " In an open-tdd entry not in go, change no build or test configuration (such as " + strings.Join(controls, ", ") + "). " + strings.Join(parts, " ")
	return strings.ReplaceAll(line, "'", string(rune(34)))
}
