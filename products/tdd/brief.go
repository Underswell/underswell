package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
)

// The workflow a phase input names, and its revision (a predecessor ran the same workflow at the
// same revision).
const (
	WorkflowName     = "tdd"
	WorkflowRevision = 1
)

// Brief is the TDD product's phase input: before each phase's agent the engine records it as the
// phase's one tdd-phase-input entry.
func Brief() *product.Brief {
	return &product.Brief{Kind: KindPhaseInput, Subject: SubjectPhaseInput, Encode: encodeBrief, Prompt: PreambleFor(DecodeInput)}
}

// PhaseInputKind is the registration of the tdd-phase-input kind: its strict decoder.
func PhaseInputKind() product.Kind {
	return product.Kind{Name: KindPhaseInput, Decode: func(raw json.RawMessage) error { _, err := DecodePhaseInput(raw); return err }}
}

// encodeBrief builds the phase input from the facts alone: the task's input, the attempt's own
// observer pin, and for a later phase every settled predecessor's observation and verdict, the
// last one's final commit as the starting commit and the Analyst's final manifest. Any reference
// that does not resolve to exactly one entry at revision 1 is an error; the kind's validation
// (Payload) checks the rest.
func encodeBriefAs(f product.BriefFacts, open bool) (json.RawMessage, error) { // open: tdd-open
	if f.Step < 1 || f.Step > len(phases) {
		return nil, fmt.Errorf("%s: the TDD workflow has no step %d", KindPhaseInput, f.Step)
	}
	if f.Input == nil {
		return nil, fmt.Errorf("%s: the task has no input", KindPhaseInput)
	}
	task, err := DecodeInput(f.Input)
	if task, err = openTaskOr(open, f.Input, task, err); err != nil {
		return nil, err
	}
	pin, err := product.One(f.Records, KindObserverPin, SubjectPin)
	if err != nil {
		return nil, fmt.Errorf("%s: the observer pin: %w", KindPhaseInput, err)
	}
	in := PhaseInput{
		Version: EvidenceVersion, Workflow: WorkflowName, WorkflowRevision: WorkflowRevision, Phase: phases[f.Step-1],
		BaseCommit: f.BaseCommit, Observer: evidenceRef(pin), Predecessors: []PredecessorRef{},
		RequiredTest: task.RequiredTest, BaselineTests: task.BaselineTests, TestPaths: task.TestPaths, Implementation: task.Implementation,
	}
	if len(f.Predecessors) != f.Step-1 {
		return nil, fmt.Errorf("%s: phase %s has %d settled predecessors, not %d", KindPhaseInput, in.Phase, len(f.Predecessors), f.Step-1)
	}
	for i, p := range f.Predecessors {
		ref, err := predecessorRef(p, i+1)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", KindPhaseInput, err)
		}
		in.Predecessors = append(in.Predecessors, ref)
		in.BaseCommit = p.FinalCommit
	}
	if len(f.Predecessors) > 0 {
		m, err := product.One(f.Predecessors[0].Records, KindProtectedTests, SubjectManifest)
		if err != nil {
			return nil, fmt.Errorf("%s: the analyst's manifest: %w", KindPhaseInput, err)
		}
		ref := evidenceRef(m)
		in.ProtectedManifest = &ref
	}
	return phasePayload(open, in)
}

// predecessorRef is the reference to settled phase p, which must be the workflow's ordinal-th:
// its observation and its immutable verdict.
func predecessorRef(p product.SettledPhase, ordinal int) (PredecessorRef, error) {
	if p.Ordinal != ordinal {
		return PredecessorRef{}, fmt.Errorf("predecessor %s has ordinal %d, not %d", p.AttemptID, p.Ordinal, ordinal)
	}
	obs, err := product.One(p.Records, KindPhaseObservation, SubjectObservation)
	if err != nil {
		return PredecessorRef{}, fmt.Errorf("predecessor %s: %w", p.AttemptID, err)
	}
	v := p.Verdict
	if v == nil {
		return PredecessorRef{}, fmt.Errorf("predecessor %s has no verdict", p.AttemptID)
	}
	return PredecessorRef{
		Phase: phases[ordinal-1], Observation: evidenceRef(obs), VerdictAttemptID: v.AttemptID, VerdictRevision: int64(v.Revision),
		VerdictEvidenceDigest: v.EvidenceDigest, VerdictSnapshotDigest: v.SnapshotDigest,
	}, nil
}

// evidenceRef is the reference of a resolved record.
func evidenceRef(r product.Record) EvidenceRef {
	return EvidenceRef{AttemptID: r.AttemptID, Kind: r.Kind, Subject: r.Subject, Digest: r.Digest, Revision: int64(r.Revision)}
}
