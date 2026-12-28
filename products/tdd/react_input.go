package tdd

import (
	"encoding/json"
	"path"
	"strings"
)

// reactTestFile accepts a TypeScript Vitest test file by Vitest's default include pattern.
func reactTestFile(p string) bool {
	base := path.Base(p)
	for _, ext := range []string{".ts", ".tsx"} {
		if stem, ok := strings.CutSuffix(base, ext); ok && (strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec")) && len(stem) > 5 {
			return true
		}
	}
	return false
}

// reactInput is the React task input (rules 7 and 8; see reactControl).
type reactInput Input

func (in reactInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != "react" {
		ps.add("language must be react")
	}
	Input(in).check(&ps)
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if !reactTestFile(packageOf(name)) {
			ps.add("test %q must sit in a TypeScript Vitest test file (name.test.tsx and the like)", name)
		}
	}
	ps = append(ps, profileInputProblems(Input(in), reactTestFile, reactControl)...)
	return ps.err()
}

// DecodeReactInput reads the task input of a React TDD task strictly.
func DecodeReactInput(raw []byte) (Input, error) {
	in, err := decode[reactInput](KindTaskInput, raw)
	return Input(in), err
}
