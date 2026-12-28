package sounder

import (
	"underswell/internal/product"
	"underswell/products/tdd"
)

// KindObserverResult is the evidence kind of the Sounder's baseline.
const KindObserverResult = "sounder/test-result"

// SubjectObserver is the subject of the Sounder's baseline.
const SubjectObserver = "sounder/test-tool/final"

// GateBaselineRecorded is the Sounder step's one gate.
const GateBaselineRecorded = "baseline-recorded"

// ContextDir is the one directory a Sounder task writes.
const ContextDir = "docs/context/"

// Product is the Sounder product. S2b: one step writes docs/context/ only, with a baseline. (checked)
func Product() product.Product {
	reference := tdd.Product()
	tool := reference.Tools[0]
	tool.Kind, tool.Subject = KindObserverResult, SubjectObserver
	kind := reference.Kinds[0]
	kind.Name = KindObserverResult
	gate := product.Gate{Name: GateBaselineRecorded, Kind: KindObserverResult, Judge: baselineRecorded}
	return product.Product{
		Name:      "sounder",
		Key:       "sounder",
		Ecosystem: "go", // the Go observer it runs
		StartStep: reference.StartStep,
		Roles:     []product.Role{{Name: "sounder"}},
		Input:     TaskInput(),
		Tools:     []product.Tool{tool},
		Kinds:     []product.Kind{kind},
		Gates:     []product.Gate{gate},
		Workflow:  []product.Step{{Role: "sounder", Tools: []string{tool.Name}, Gates: []string{gate.Name}, Inputs: []string{product.InputInstruction}, Writes: []string{ContextDir}}}, ToolTmp: reference.ToolTmp, // the Go observer's /tmp
	}
}

// baselineRecorded passes on any exit code when a decoded result exists, and fails when the result is
// missing, does not decode, timed out or holds an empty stream.
func baselineRecorded(ev product.Evidence) product.Judgment {
	if len(ev.Payload) == 0 {
		return product.Judgment{Reason: "no baseline result was recorded"}
	}
	p, err := tdd.Decode(ev.Payload)
	if err != nil {
		return product.Judgment{Reason: "the baseline result does not decode: " + err.Error()}
	}
	if p.TimedOut {
		return product.Judgment{Reason: "the baseline run timed out"}
	}
	if p.OutputBytes == 0 {
		return product.Judgment{Reason: "the baseline run wrote no output"}
	}
	return product.Judgment{Passed: true}
}
