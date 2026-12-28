package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// JavaLanderInput registers the input: required (never optional), and its one step writes the whole worktree, as Go's
// one-step product's does; the expected-files gate holds every other path to its base.
func JavaLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeJavaExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeJavaExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the Java lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
	}
}

// encodeJavaExpectedBrief records the Java lander's expected files in the one-step brief, so the expected-files gate
// reads them as it reads Go's.
func encodeJavaExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeJavaExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
