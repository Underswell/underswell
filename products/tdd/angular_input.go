package tdd

import (
	"encoding/json"
	"fmt"
	"slices"

	"underswell/internal/product"
)

// DecodeAngularInput reads the task input of an Angular TDD task: the same task-fixed input as DecodeInput, with
// the language "angular" and every named test in a spec file. Where the project is, the create check holds. The
// language must be angular and every named test sits in a spec file. (checked)
func DecodeAngularInput(raw []byte) (Input, error) {
	in, err := decode[angularInput](KindTaskInput, raw)
	return Input(in), err
}

type angularInput Input

func (in angularInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var language string
	if json.Unmarshal(in.Language, &language) != nil || language != "angular" {
		ps.add("language must be angular")
	}
	Input(in).check(&ps)
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if !angularSpecFile(packageOf(name)) {
			ps.add("test %q must sit in a spec file (name.spec.ts or name.test.ts)", name)
		}
	}
	ps = append(ps, profileInputProblems(Input(in), angularSpecFile, angularControl)...)
	return ps.err()
}

// AngularTaskInput is the registration of the Angular task input: its strict decoder and each phase's
// write paths, as TaskInput is for a Go task. The Angular input's decoder and its write paths per
// phase. (checked)
func AngularTaskInput() *product.TaskInput {
	return &product.TaskInput{Decode: func(raw []byte) error { _, err := DecodeAngularInput(raw); return err }, Writes: angularInputWrites}
}

func angularInputWrites(raw []byte, step int) ([]string, error) {
	in, err := DecodeAngularInput(raw)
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
