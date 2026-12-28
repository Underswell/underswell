package tdd

// The open mode's TDD workflow (cut 2): any project, run in its own image. Its input names one test as "file::name";
// the file of that test is the protected test, and Underswell's judge in the container decides red and green
// (internal/openresult).

import (
	"encoding/json"
	"errors"
	"fmt"

	"underswell/internal/openresult"
	"underswell/internal/product"
	"underswell/internal/writepaths"
)

const openLanguage = "open"

// IsOpenInput says whether raw is an input of the open workflow.
func IsOpenInput(raw []byte) bool {
	return openresult.IsOpenInput(raw)
}

// openTest is the named test of the open form. "::" alone tells it from a Go test name: a folder may be "X.Tests".
func openTest(name string) (openresult.Test, bool) {
	return openresult.Parse(name)
}

// DecodeOpenInput reads {"version":1,"language":"open","required_test":"path/of/test::name"} strictly; the rest of the
// input is derived from it.
func DecodeOpenInput(raw []byte) (Input, error) {
	var in struct {
		Version      int
		Language     string
		RequiredTest string `json:"required_test"`
	}
	var keys map[string]json.RawMessage
	if err := errors.Join(noRepeatedKeys(raw), json.Unmarshal(raw, &keys), json.Unmarshal(raw, &in)); err != nil || len(keys) != 3 {
		return Input{}, fmt.Errorf("%s: an open input has exactly version, language and required_test: %v", KindTaskInput, err)
	}
	t, ok := openTest(in.RequiredTest)
	if in.Version != 1 || in.Language != openLanguage || !ok || len(in.RequiredTest) > MaxNameBytes ||
		t.File == writepaths.All || writepaths.Check([]string{t.File}) != nil {
		return Input{}, fmt.Errorf("%s: an open input is version 1, language open and a required_test of the form path/of/test::name, not %q", KindTaskInput, raw)
	}
	return Input{Version: 1, RequiredTest: in.RequiredTest, BaselineTests: []string{}, TestPaths: []string{t.File}, Implementation: []string{},
		Language: json.RawMessage(`"open"`)}, nil
}

// encodeBrief is the phase input of every workflow but tdd-open, and encodeOpenBrief of that one.
func encodeBrief(f product.BriefFacts) (json.RawMessage, error) { return encodeBriefAs(f, false) }

func encodeOpenBrief(f product.BriefFacts) (json.RawMessage, error) { return encodeBriefAs(f, true) }

// openTaskOr is the task of tdd-open read by its own decoder, else what DecodeInput said.
func openTaskOr(open bool, raw []byte, in Input, err error) (Input, error) {
	if open {
		return DecodeOpenInput(raw)
	}
	return in, err
}

func phasePayload(open bool, in PhaseInput) ([]byte, error) {
	if open {
		return encode(KindPhaseInput, openPhaseInput(in))
	}
	return in.Payload()
}

// openTaskInput leaves every phase the whole project: the gates judge what may change.
func openTaskInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: func(raw []byte) error { _, err := DecodeOpenInput(raw); return err },
		Writes: func([]byte, int) ([]string, error) { return []string{writepaths.All}, nil },
	}
}

// forms are the decoders of a workflow's evidence. The task's configured product names them, never a key of the
// evidence: only tdd-open takes the open forms.
type forms struct {
	open        bool
	input       func([]byte) (PhaseInput, error)
	observation func([]byte) (PhaseObservation, error)
	result      func(json.RawMessage) (Payload, error)
}

var (
	closedForms = forms{false, DecodePhaseInput, DecodeObservation, Decode}
	openForms   = forms{true, decodeOpenPhaseInput, decodeOpenObservation, decodeOpen}
)

type openPhaseInput PhaseInput

func (in openPhaseInput) validate() error { return PhaseInput(in).validateAs(true) }

type openPhaseObservation PhaseObservation

func (o openPhaseObservation) validate() error { return PhaseObservation(o).validateAs(true) }

func decodeOpenPhaseInput(raw []byte) (PhaseInput, error) {
	in, err := decode[openPhaseInput](KindPhaseInput, raw)
	return PhaseInput(in), err
}

func decodeOpenObservation(raw []byte) (PhaseObservation, error) {
	o, err := decode[openPhaseObservation](KindPhaseObservation, raw)
	return PhaseObservation(o), err
}

// openKinds are kinds with the open workflow's decoders in place of the closed ones.
func openKinds(kinds []product.Kind) {
	for i := range kinds {
		switch kinds[i].Name {
		case KindTestResult:
			kinds[i].Decode = func(raw json.RawMessage) error { _, err := decodeOpen(raw); return err }
			kinds[i].Agree = agreeOpen
		case KindPhaseInput:
			kinds[i].Decode = func(raw json.RawMessage) error { _, err := decodeOpenPhaseInput(raw); return err }
		case KindPhaseObservation:
			kinds[i].Decode = func(raw json.RawMessage) error { _, err := decodeOpenObservation(raw); return err }
		}
	}
}
