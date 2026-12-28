package tdd

import (
	"encoding/json"
	"fmt"

	"underswell/internal/product"
)

// SetGates is every gate of the workflow as a set gate of the core, in PhaseGates' order: the
// trusted read adapter decodes the settled set the verifier loaded, and the gate judges it. A set
// the adapter cannot decode fails the gate, naming why.
func SetGates() []product.SetGate { return setGatesOf(PhaseGates(), closedForms) }

func setGatesOf(gates []PhaseGate, as forms) []product.SetGate {
	var out []product.SetGate
	for _, g := range gates {
		judge := g.Judge
		out = append(out, product.SetGate{Name: g.Name, Judge: func(f product.SetFacts) product.Judgment {
			s, err := phaseSetOf(f, as)
			if err != nil {
				return product.Judgment{Reason: "settled set: " + err.Error()}
			}
			return judge(s)
		}})
	}
	return out
}

// phaseSet decodes f strictly. The task's base commit is the Analyst's settled phase input, read
// only as the Analyst's observation binds it by digest; never a new read. The re-run's product
// binary is the engine's digest.
func phaseSet(f product.SetFacts) (PhaseSet, error) { return phaseSetOf(f, closedForms) }

func phaseSetOf(f product.SetFacts, as forms) (PhaseSet, error) {
	var s PhaseSet
	var err error
	if s.Phase, err = phaseRecord(f.TaskID, f.Phase, as); err != nil {
		return PhaseSet{}, err
	}
	for _, q := range f.Predecessors {
		r, err := phaseRecord(f.TaskID, q, as)
		if err != nil {
			return PhaseSet{}, err
		}
		s.Predecessors = append(s.Predecessors, r)
	}
	analyst := s.Phase
	if analyst.phase() != Analyst {
		if len(s.Predecessors) == 0 || s.Predecessors[0].phase() != Analyst {
			return PhaseSet{}, fmt.Errorf("no settled analyst phase holds the task's base commit")
		}
		analyst = s.Predecessors[0]
	}
	if analyst.Observation.PhaseInput != analyst.InputRef {
		return PhaseSet{}, fmt.Errorf("the analyst's observation does not bind its phase input %s", analyst.InputRef.Digest)
	}
	s.TaskBaseCommit = analyst.Input.BaseCommit
	if r := f.Rerun; r != nil {
		res, err := as.result(r.Payload)
		if err != nil {
			return PhaseSet{}, fmt.Errorf("the re-run: %w", err)
		}
		s.Rerun = &Rerun{Result: res, ImageDigest: r.ImageDigest, ProductBuildDigest: r.BinaryDigest}
		if as.open && s.Phase.phase() == Analyst {
			if res.Open == nil {
				s.Rerun.WitnessProblem = "Underswell could not judge the second run"
			} else {
				w := openWitness(*res.Open, s.Phase.Input.RequiredTest)
				s.Rerun.Witness = &w
			}
		} else if s.Phase.phase() == Analyst {
			if w, err := Witness(r.Stdout, s.Phase.Input.RequiredTest); err != nil {
				s.Rerun.WitnessProblem = err.Error()
			} else {
				s.Rerun.Witness = &w
			}
		}
	}
	return s, nil
}

// phaseRecord decodes one settled phase: each TDD entry and the candidate snapshot exactly once,
// the Analyst's starting manifest, and its verdict.
func phaseRecord(taskID string, sp product.SettledPhase, as forms) (PhaseRecord, error) {
	r := PhaseRecord{AttemptID: sp.AttemptID, TaskID: taskID, Ordinal: sp.Ordinal, Status: sp.Status, FinalCommit: sp.FinalCommit}
	if r.phase() == "" {
		return PhaseRecord{}, fmt.Errorf("attempt %s ran step %d, which is no TDD phase", sp.AttemptID, sp.Ordinal)
	}
	var snap struct {
		ContentDigest string `json:"content_digest"`
	}
	entries := []struct {
		kind, subject string
		ref           *EvidenceRef
		decode        func(json.RawMessage) error
	}{
		{KindObserverPin, SubjectPin, &r.PinRef, func(b json.RawMessage) (err error) { r.Pin, err = DecodePin(b); return }},
		{KindPhaseInput, SubjectPhaseInput, &r.InputRef, func(b json.RawMessage) (err error) { r.Input, err = as.input(b); return }},
		{KindTestResult, SubjectTest, &r.ResultRef, func(b json.RawMessage) (err error) { r.Result, err = as.result(b); return }},
		{kindSnapshot, subjectSnapshot, &r.SnapshotRef, func(b json.RawMessage) error {
			// The core's entry, already judged by the verifier; only its content digest is read.
			if err := json.Unmarshal(b, &snap); err != nil || snap.ContentDigest == "" {
				return fmt.Errorf("%s: no content digest", kindSnapshot)
			}
			r.SnapshotDigest = snap.ContentDigest
			return nil
		}},
		{KindProtectedTests, SubjectManifest, &r.ManifestRef, func(b json.RawMessage) (err error) { r.Manifest, err = DecodeManifest(b); return }},
		{KindPhaseObservation, SubjectObservation, &r.ObservationRef, func(b json.RawMessage) (err error) {
			r.Observation, err = as.observation(b)
			return
		}},
	}
	for _, e := range entries {
		rec, err := product.One(sp.Records, e.kind, e.subject)
		if err != nil {
			return PhaseRecord{}, fmt.Errorf("attempt %s: %w", sp.AttemptID, err)
		}
		*e.ref = evidenceRef(rec)
		if err := e.decode(rec.Payload); err != nil {
			return PhaseRecord{}, fmt.Errorf("attempt %s: %w", sp.AttemptID, err)
		}
	}
	if r.phase() == Analyst {
		rec, err := product.One(sp.Records, KindProtectedTests, SubjectStartManifest)
		if err != nil {
			return PhaseRecord{}, fmt.Errorf("attempt %s: %w", sp.AttemptID, err)
		}
		m, err := DecodeManifest(rec.Payload)
		if err != nil {
			return PhaseRecord{}, fmt.Errorf("attempt %s: %w", sp.AttemptID, err)
		}
		r.StartManifest = &m
	}
	if v := sp.Verdict; v != nil {
		r.Verdict = &Verdict{Outcome: v.Outcome, Revision: int64(v.Revision), EvidenceDigest: v.EvidenceDigest, SnapshotDigest: v.SnapshotDigest}
	}
	return r, nil
}
