package engine

import (
	"slices"

	"underswell/internal/streamwatch"
)

// RefusedTurn is a turn that does not count: a rule of its watch was broken, or what ran the model is not
// what was set. Its work is not to be kept as the project's. A turn that only ended badly (cut, time over,
// the provider's error) is another error, and its work is kept.
type RefusedTurn struct{ Why string }

func (r RefusedTurn) Error() string { return r.Why }

// Refused marks the kind, so that who asks needs no import of the engine.
func (RefusedTurn) Refused() {}

// openCodeEnds are the finish reasons of a step that OpenCode names as its own failure. Every other reason,
// an unknown or a missing one too, is a refusal.
var openCodeEnds = []string{"length", "content-filter", "error"}

// cutTurn says whether the broken rule is only the provider's own failure.
func cutTurn(v *streamwatch.Violation) bool {
	if v.Reason == "step-failed" {
		return slices.Contains(openCodeEnds, v.Finish)
	}
	return slices.Contains(cutRules, v.Reason)
}

func broke(v *streamwatch.Violation) string { return "watch: " + v.Reason + ": " + v.Detail }
