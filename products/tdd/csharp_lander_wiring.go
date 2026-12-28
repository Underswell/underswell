package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// CSharpLanderInput registers the input: required (never optional), and its one step writes the whole worktree, as Go's
// one-step product's does; the expected-files gate holds every other path to its base.
func CSharpLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeCSharpExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeCSharpExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the C# lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
	}
}

// encodeCSharpExpectedBrief records the C# lander's expected files in the one-step brief, so the expected-files gate
// reads them as it reads Go's.
func encodeCSharpExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeCSharpExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
