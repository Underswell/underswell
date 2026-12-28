package product

import (
	"encoding/json"
	"errors"
	"slices"
)

// Observation is set by a product whose phases record what was observed (the phase's input, pin,
// result, candidate snapshot and manifest by reference, and what the product's trusted collector
// derives from its tools' bounded streams). The engine builds it from ObservationFacts alone, after
// the phase's other evidence, and records it as one entry of Kind and Subject.
type Observation struct {
	Kind, Subject string // the ledger kind (the product's own) and subject of the entry
	// Encode turns the facts into the entry's payload. It is pure: no I/O, no clock. An error that
	// wraps ErrNotObserved fails the attempt (the phase's own evidence proves the observation
	// impossible); any other error errors it.
	Encode func(ObservationFacts) (json.RawMessage, error)
	// Explain, when set, is asked before the teardown with the facts so far (the entries appended before the agent and
	// the tool streams). ok says that Encode will fail with ErrNotObserved: the engine then reads the final commit's
	// Change while the worktree lives and, when Encode fails so, records note(change) as the attempt's commit-change
	// entry and names it in the reason. It is pure, as Encode.
	Explain func(ObservationFacts) (note func(Change) string, ok bool)
}

// NoteBytes bounds an Explain note: at most 512 bytes of UTF-8 plain text.
const NoteBytes = 512

// Change is an attempt's final commit against its base commit, as the engine reads it for Explain.
type Change struct {
	Paths   []string  // the changed paths, in git's order (added, modified and deleted)
	Blocked []Blocked // from the first changed paths, each line that starts with BLOCKED after its indent and comment mark
	Problem string    // why the change was not read whole ("" when it was)
}

// Blocked is one BLOCKED line of a changed path, from the word BLOCKED to the end of the line.
type Blocked struct{ Path, Line string }

// ErrNotObserved marks an Observation error that is a judgment of the phase's evidence, not an
// infrastructure failure: the attempt fails with it.
var ErrNotObserved = errors.New("not observed")

// ObservationFacts is what the engine gives an Observation: the attempt's step (from 1), every
// entry of the attempt in append order with its identity, and the bounded standard output of each
// product tool that ran on the final commit, in run order.
type ObservationFacts struct {
	Step    int
	Records []Record
	Runs    []ToolStream
}

// ToolStream is the kept standard output of one product tool's run.
type ToolStream struct {
	Tool   string
	Stdout []byte
}

// checkObservation reports, through bad, an observation that names no kind of p (or a core kind),
// or lacks its subject or its encoder.
func checkObservation(p Product, reserved []string, bad func(format string, args ...any)) {
	o := p.Observation
	if o == nil {
		return
	}
	if slices.Contains(reserved, o.Kind) || !slices.ContainsFunc(p.Kinds, func(k Kind) bool { return k.Name == o.Kind }) {
		bad("the observation records kind %q, which the product does not register", o.Kind)
	}
	if o.Subject == "" {
		bad("the observation has no subject")
	}
	if o.Encode == nil {
		bad("the observation has no Encode")
	}
}
