package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// KotlinLanderInput registers the input: required (never optional), and its one step writes the whole worktree, as Go's
// one-step product's does; the expected-files gate holds every other path to its base.
func KotlinLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeKotlinExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeKotlinExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the Kotlin lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
	}
}

// encodeKotlinExpectedBrief records the Kotlin lander's expected files in the one-step brief, so the expected-files
// gate reads them as it reads Go's.
func encodeKotlinExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeKotlinExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
