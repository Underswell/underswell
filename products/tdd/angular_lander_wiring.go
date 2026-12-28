package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// AngularLanderInput registers the input: required (never optional), and its one step writes what its expected files name.
func AngularLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeAngularExpectedFiles(raw); return err },
		Writes: func(raw []byte, step int) ([]string, error) {
			if _, err := DecodeAngularExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the Angular lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
		Changes: func(raw []byte) ([]string, []string, error) {
			in, err := DecodeAngularExpectedFiles(raw)
			adds, removes := expectedChanges(in.Files)
			return adds, removes, err
		},
	}
}

// encodeAngularExpectedBrief records the Angular lander's expected files in the one-step brief, so the expected-files
// gate reads them as it reads Go's.
func encodeAngularExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeAngularExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
