package tdd

import (
	"encoding/json"
	"fmt"
	"slices"

	"underswell/internal/product"
	"underswell/internal/writepaths"
)

// ReactLanderInput registers the input: required (never optional), a task of expected files or a dependency change. The one step of
// expected files writes the whole worktree, as Go's one-step product's does, and the expected-files gate holds every other path to
// its base; a dependency change writes only the manifests it lists.
func ReactLanderInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: decodeReactLander,
		Writes: func(raw []byte, step int) ([]string, error) {
			if d, isDeps, err := reactDepsOf(raw); isDeps {
				if err != nil {
					return nil, err
				}
				if step != 0 {
					return nil, fmt.Errorf("the React lander has no step %d", step+1)
				}
				return slices.Clone(d.Dependencies), nil
			}
			if _, err := DecodeReactExpectedFiles(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("the React lander has no step %d", step+1)
			}
			return []string{writepaths.All}, nil
		},
		Changes: func(raw []byte) ([]string, []string, error) {
			if _, isDeps, err := reactDepsOf(raw); isDeps {
				return nil, nil, err
			}
			in, err := DecodeReactExpectedFiles(raw)
			adds, removes := expectedChanges(in.Files)
			return adds, removes, err
		},
	}
}

// encodeReactExpectedBrief records the React lander's expected files in the one-step brief, so the expected-files gate
// reads them as it reads Go's.
func encodeReactExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	in, err := DecodeReactExpectedFiles(f.Input)
	if err != nil {
		return nil, err
	}
	return encode(KindExpectedFiles, ExpectedBrief{Version: EvidenceVersion, Given: true, Files: in.Files})
}
