package tdd

import (
	"encoding/json"
	"errors"
	"fmt"

	"underswell/internal/product"
)

// observerName is the registry name of the observer's command, whose stream the witness is read from.
const observerName = "observer"

// Observe is the TDD product's phase observation: after each phase's evidence the engine records it
// as the phase's one tdd-phase-observation entry.
func Observe() *product.Observation {
	return ObserveFor(observerName)
}

// ObservationKind is the registration of the tdd-phase-observation kind: its strict decoder.
func ObservationKind() product.Kind {
	return product.Kind{Name: KindPhaseObservation, Decode: func(raw json.RawMessage) error { _, err := DecodeObservation(raw); return err }}
}

// encodeObservation builds the observation from the facts alone: a reference to each of the
// phase's own entries (its input, pin, result, candidate snapshot and final manifest) and, for the
// Analyst, the Red witness of the named test from the observer's stream. A stream that proves no
// witness wraps product.ErrNotObserved, so the attempt fails; anything else missing is an error.
func encodeObservation(f product.ObservationFacts) (json.RawMessage, error) {
	return encodeObservationFor(observerName, f)
}

func encodeObservationFor(tool string, f product.ObservationFacts) (json.RawMessage, error) {
	return encodeObservationOf(tool, closedForms, f)
}

func encodeObservationOf(tool string, as forms, f product.ObservationFacts) (json.RawMessage, error) {
	if f.Step < 1 || f.Step > len(phases) {
		return nil, fmt.Errorf("%s: the TDD workflow has no step %d", KindPhaseObservation, f.Step)
	}
	o := PhaseObservation{Version: EvidenceVersion, Phase: phases[f.Step-1]}
	refs := []struct {
		to            *EvidenceRef
		kind, subject string
	}{
		{&o.PhaseInput, KindPhaseInput, SubjectPhaseInput},
		{&o.Observer, KindObserverPin, SubjectPin},
		{&o.Result, KindTestResult, SubjectTest},
		{&o.CandidateSnapshot, kindSnapshot, subjectSnapshot},
		{&o.Manifest, KindProtectedTests, SubjectManifest},
	}
	var input PhaseInput
	var result product.Record
	for _, r := range refs {
		rec, err := product.One(f.Records, r.kind, r.subject)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", KindPhaseObservation, err)
		}
		*r.to = evidenceRef(rec)
		if r.kind == KindTestResult {
			result = rec
		}
		if r.kind == KindPhaseInput {
			if input, err = as.input(rec.Payload); err != nil {
				return nil, fmt.Errorf("%s: %w", KindPhaseObservation, err)
			}
		}
	}
	if input.Phase != o.Phase {
		return nil, fmt.Errorf("%s: step %d is phase %s, its input names %s", KindPhaseObservation, f.Step, o.Phase, input.Phase)
	}
	if as.open && o.Phase == Analyst { // the open judge's witness
		p, err := as.result(result.Payload)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", KindPhaseObservation, err)
		}
		if p.Open == nil {
			return nil, fmt.Errorf("%s: %w: Underswell could not judge this run (exit status %d, timed out %v)", KindPhaseObservation, product.ErrNotObserved, p.ExitCode, p.TimedOut)
		}
		w := openWitness(*p.Open, input.RequiredTest)
		o.Witness = &w
	} else if o.Phase == Analyst {
		stream, err := observerStreamFor(tool, f.Runs)
		if err != nil {
			return nil, err
		}
		w, err := Witness(stream, input.RequiredTest)
		if errors.As(err, new(testErrored)) {
			err = fmt.Errorf("%w. %s", err, ruleFor(toolLanguage(tool)).analyst)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w: %w", KindPhaseObservation, product.ErrNotObserved, observerNotRun(stream, result, err))
		}
		o.Witness = &w
	}
	if as.open {
		return encode(KindPhaseObservation, openPhaseObservation(o))
	}
	return o.Payload()
}

// observerStream is the kept standard output of the one observer run.
func observerStream(runs []product.ToolStream) ([]byte, error) {
	return observerStreamFor(observerName, runs)
}

func observerStreamFor(tool string, runs []product.ToolStream) ([]byte, error) {
	var found [][]byte
	for _, r := range runs {
		if r.Tool == tool {
			found = append(found, r.Stdout)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("%s: %d runs of the %s, want one", KindPhaseObservation, len(found), tool)
	}
	return found[0], nil
}

// ObserveFor is the phase observation read from the stream of the observer tool named tool. The observation reads the
// stream of the observer tool it is given.
func ObserveFor(tool string) *product.Observation { return observeFor(tool, closedForms) }

func observeFor(tool string, as forms) *product.Observation {
	return &product.Observation{Kind: KindPhaseObservation, Subject: SubjectObservation, Encode: func(f product.ObservationFacts) (json.RawMessage, error) { return encodeObservationOf(tool, as, f) },
		Explain: func(f product.ObservationFacts) (func(product.Change) string, bool) { return explainFor(tool, as, f) }}
}
