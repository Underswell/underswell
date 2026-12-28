package planner

import (
	"underswell/internal/plan"
	"underswell/products/tdd"
)

// openExample is the example input of an open-tdd entry: the real tdd.Input, for Go (no language).
func openExample() any {
	return tdd.Input{Version: 1, RequiredTest: "example.TestExample", BaselineTests: []string{}, TestPaths: []string{"example_test.go"}, Implementation: []string{"example.go"}}
}

// quotedExample is the example input of the quoted entry E1 of the plan example: the real tdd.ExpectedFiles, for Go (no language).
func quotedExample() any {
	return tdd.ExpectedFiles{Version: 1, Files: map[string]string{"docs/example.md": plan.AfterToken[1:] + "docs/example.md"}}
}

// inputExample is an example value as one line of JSON.
func inputExample(v any) string { return jsonText(v) }
