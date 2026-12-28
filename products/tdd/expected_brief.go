package tdd

import (
	"encoding/json"
	"errors"

	"underswell/internal/product"
)

// SubjectExpectedFiles is the subject of the one-step product's brief.
const SubjectExpectedFiles = "tdd/expected-files"

// ExpectedBrief is the brief's payload: the task's expected files, or Given false when it brought none.
type ExpectedBrief struct {
	Version int               `json:"version"`
	Given   bool              `json:"given"`
	Files   map[string]string `json:"expected_files,omitempty"`
}

func (b ExpectedBrief) validate() error {
	if !b.Given {
		if b.Version != EvidenceVersion || b.Files != nil {
			return errors.New("a brief with given false has version 1 and no expected files")
		}
		return nil
	}
	return ExpectedFiles{Version: b.Version, Files: b.Files}.validate()
}

// DecodeExpectedBrief reads a brief payload strictly (decode).
func DecodeExpectedBrief(raw []byte) (ExpectedBrief, error) {
	return decode[ExpectedBrief](KindExpectedFiles, raw)
}

func encodeExpectedBrief(f product.BriefFacts) (json.RawMessage, error) {
	b := ExpectedBrief{Version: EvidenceVersion}
	if f.Input != nil {
		in, err := DecodeExpectedFiles(f.Input)
		if err != nil {
			return nil, err
		}
		b.Given, b.Files = true, in.Files
	}
	return encode(KindExpectedFiles, b)
}

// ExpectedBriefKind registers the brief's kind with its strict decoder.
func ExpectedBriefKind() product.Kind {
	return product.Kind{Name: KindExpectedFiles, Decode: func(raw json.RawMessage) error { _, err := DecodeExpectedBrief(raw); return err }}
}

// ExpectedFilesBrief records the task's expected files in the ledger before the agent.
func ExpectedFilesBrief() *product.Brief {
	return &product.Brief{Kind: KindExpectedFiles, Subject: SubjectExpectedFiles, Encode: encodeExpectedBrief}
}
