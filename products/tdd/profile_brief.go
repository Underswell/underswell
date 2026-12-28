package tdd

import (
	"encoding/json"

	"underswell/internal/product"
)

// BriefFor is Brief for a profile: the task's input is read by decode, and the phase input is built from it as for a Go
// task (the language is not part of the phase input).
func BriefFor(decode func([]byte) (Input, error)) *product.Brief {
	encode := func(f product.BriefFacts) (json.RawMessage, error) {
		in, err := decode(f.Input)
		if err != nil {
			return nil, err
		}
		in.Language = nil
		if f.Input, err = json.Marshal(in); err != nil {
			return nil, err
		}
		return encodeBrief(f)
	}
	return &product.Brief{Kind: KindPhaseInput, Subject: SubjectPhaseInput, Encode: encode, Prompt: PreambleFor(decode)}
}

// gradleBriefFor is BriefFor for the Gradle variant of a profile: its preamble names the Gradle files.
func gradleBriefFor(decode func([]byte) (Input, error)) *product.Brief {
	b := BriefFor(decode)
	b.Prompt = preambleFrom(decode, gradlePreamble)
	return b
}
