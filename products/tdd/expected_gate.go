package tdd

import (
	"strings"

	"underswell/internal/product"
)

// GateExpectedFiles is the one-step product's set gate.
const GateExpectedFiles = "expected-files"

// ExpectedFilesGate judges the attempt's settled brief and manifests (expectedReasons): a brief of
// given false passes (limit L-a), and a set it cannot read fails, naming why.
func ExpectedFilesGate() product.SetGate {
	return product.SetGate{Name: GateExpectedFiles, Judge: func(f product.SetFacts) product.Judgment {
		b, m, err := expectedSet(f.Phase.Records)
		if err != nil {
			return product.Judgment{Reason: "settled set: " + err.Error()}
		}
		rs := expectedReasons(b.Files, m)
		return product.Judgment{Passed: len(rs) == 0, Reason: strings.Join(rs, "; ")}
	}}
}

// expectedSet decodes the attempt's settled brief and, when it is given, its start and final
// manifests.
func expectedSet(recs []product.Record) (ExpectedBrief, [2]ProtectedTests, error) {
	var m [2]ProtectedTests
	rec, err := product.One(recs, KindExpectedFiles, SubjectExpectedFiles)
	if err != nil {
		return ExpectedBrief{}, m, err
	}
	b, err := DecodeExpectedBrief(rec.Payload)
	for i, s := range []string{SubjectStartManifest, SubjectManifest} {
		if err == nil && b.Given {
			if rec, err = product.One(recs, KindProtectedTests, s); err == nil {
				m[i], err = DecodeManifest(rec.Payload)
			}
		}
	}
	return b, m, err
}
