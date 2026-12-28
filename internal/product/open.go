package product

import (
	"encoding/json"

	"underswell/internal/sandbox"
)

// EnvFor, set only by the open mode's judge, says what its run is told beside its argv: the engine gives the
// task's input and {"step","base"}, the verifier no input and the recorded payload.

// SpecFor is Spec, or for a tool with EnvFor the run as root in the project's own environment (the image's), which
// the judge needs to run the project's commands, with what EnvFor says added.
func (t Tool) SpecFor(input, recorded json.RawMessage) sandbox.ExecSpec {
	s := t.Spec()
	if t.EnvFor != nil {
		s.Env, s.Inherit, s.User = t.EnvFor(input, recorded), true, "0:0"
	}
	return s
}
