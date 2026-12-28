package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// RustLanderInput registers the input: required (never optional), and its one step writes the whole worktree, as Go's
// one-step product's does; the expected-files gate holds every other path to its base.
func RustLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeRustExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeRustExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the Rust lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
	}
}

// encodeRustExpectedBrief records the Rust lander's expected files in the one-step brief, so the expected-files gate
// reads them as it reads Go's.
func encodeRustExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeRustExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
