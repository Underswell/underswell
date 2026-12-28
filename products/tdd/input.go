package tdd

import (
	"encoding/json"
	"fmt"
	"slices"

	"underswell/internal/product"
)

// KindTaskInput names the task input in the refusals of its strict decoder. The input is not a
// ledger entry: the core stores it with the task.
const KindTaskInput = "tdd-task-input"

// Input is the task-fixed input of the TDD workflow, given by the person who creates the task and
// fixed before the first agent runs: the named test, the baseline tests, the Analyst's test paths
// and the implementation allowlist.
type Input struct {
	Version        int             `json:"version"`
	RequiredTest   string          `json:"required_test"`
	BaselineTests  []string        `json:"baseline_tests"`
	TestPaths      []string        `json:"test_paths"`
	Implementation []string        `json:"implementation"`
	Language       json.RawMessage `json:"language,omitempty"`
}

func (in Input) validate() error {
	var ps problems
	ps.version(in.Version)
	var decodedLanguage string
	// A missing language is Go; every other value but go is refused. (checked)
	if len(in.Language) != 0 && (json.Unmarshal(in.Language, &decodedLanguage) != nil || decodedLanguage != "go") {
		ps.add("unsupported language %s", in.Language)
	}
	in.check(&ps)
	return ps.err()
}

// check applies the task-fixed rules shared by task input and phase input. Each enclosing
// payload validates its own version and, for a phase input, its phase-specific references.
func (in Input) check(ps *problems) {
	if !testPattern.MatchString(in.RequiredTest) || len(in.RequiredTest) > MaxNameBytes {
		ps.add("required test %q is not a package-qualified test name", in.RequiredTest)
	}
	ps.list("baseline tests", in.BaselineTests, false)
	ps.sortedUnique("baseline tests", in.BaselineTests)
	for _, b := range in.BaselineTests {
		if !testPattern.MatchString(b) {
			ps.add("baseline test %q is not a package-qualified test name", b)
		}
	}
	if slices.Contains(in.BaselineTests, in.RequiredTest) {
		ps.add("the required test %q is also a baseline test", in.RequiredTest)
	}
	ps.paths("test paths", in.TestPaths)
	ps.paths("implementation", in.Implementation)
	for _, tp := range in.TestPaths {
		for _, ip := range in.Implementation {
			if overlap(tp, ip) {
				ps.add("test path %q and implementation path %q overlap (they must be disjoint)", tp, ip)
			}
		}
	}
}

// DecodeInput reads a task input strictly: one JSON object, no repeated key, no unknown field,
// nothing after it, version 1, every value valid.
func DecodeInput(raw []byte) (Input, error) { return decode[Input](KindTaskInput, raw) }

// TaskInput is the registration of the TDD product's task input: its strict decoder and each
// phase's write paths: the Analyst writes only its test paths, the Developer and the Refactorer
// only the implementation allowlist.
func TaskInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeInput(raw); return err },
		Writes: inputWrites,
	}
}

func inputWrites(raw []byte, step int) ([]string, error) {
	in, err := DecodeInput(raw)
	if err != nil {
		return nil, err
	}
	switch {
	case step == Analyst.Ordinal()-1:
		return slices.Clone(in.TestPaths), nil
	case step == Developer.Ordinal()-1, step == Refactorer.Ordinal()-1:
		return slices.Clone(in.Implementation), nil
	}
	return nil, fmt.Errorf("the TDD workflow has no step %d", step+1)
}
