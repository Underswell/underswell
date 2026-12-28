package tdd

import (
	"encoding/json"
	"fmt"
	"time"

	"underswell/internal/product"
)

// Pin is the TDD product's observer pin: the engine records it before each phase's agent, from the
// facts it measured, as the phase's one tdd-observer-pin entry.
func Pin() *product.Pin {
	return PinFor(observerName)
}

// PinKind is the registration of the tdd-observer-pin kind: its strict decoder.
func PinKind() product.Kind {
	return product.Kind{Name: KindObserverPin, Decode: func(raw json.RawMessage) error { _, err := DecodePin(raw); return err }}
}

// encodePin is the pin of the measured facts. A timeout that is not a whole number of
// milliseconds cannot be recorded exactly and is refused; every other field is checked by the
// kind's own validation (Payload).
func encodePin(f product.PinFacts) (json.RawMessage, error) {
	if f.Timeout%time.Millisecond != 0 {
		return nil, fmt.Errorf("%s: the timeout %v is not a whole number of milliseconds", KindObserverPin, f.Timeout)
	}
	p := ObserverPin{
		Version: EvidenceVersion, Command: f.Tool, Argv: f.Argv, Env: f.Env, TimeoutMS: f.Timeout.Milliseconds(),
		StdoutCap: f.OutputCap, StderrCap: f.OutputCap, ImageDigest: f.Image, ProductBuildDigest: f.Binary,
	}
	if r := f.Remote; r != nil {
		p.EnvironmentRow, p.IdentityDigest, p.EnvironmentDigest, p.CommandDigest = r.Row, r.Identity, r.Environment, r.Command
	}
	return p.Payload()
}

// PinFor is the pin of the observer tool named tool. The pin names the observer tool it is given.
// (checked)
func PinFor(tool string) *product.Pin {
	return &product.Pin{Tool: tool, Kind: KindObserverPin, Subject: SubjectPin, Encode: encodePin}
}
