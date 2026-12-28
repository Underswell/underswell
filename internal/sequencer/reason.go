package sequencer

import (
	"context"
	"strings"
)

// MaxReason is plan_outcomes' bound on a stop's reason, in bytes (migration 011).
const MaxReason = 4096

// CutMark ends a reason that was cut; it counts inside MaxReason.
const CutMark = " [cut]"

// NoReason is the reason of a stop that has none: plan_outcomes refuses an empty one (migration 011).
const NoReason = "stopped with no reason"

// boundReason is reason as valid UTF-8 (each invalid byte becomes "?"), cut when it is longer than
// MaxReason bytes: its longest prefix that ends at a rune boundary and leaves room for CutMark,
// then CutMark.
func boundReason(reason string) string {
	reason = strings.ToValidUTF8(reason, "?")
	if len(reason) <= MaxReason {
		return reason
	}
	n := MaxReason - len(CutMark)
	for n > 0 && reason[n]&0xC0 == 0x80 {
		n--
	}
	return reason[:n] + CutMark
}

// boundedStore bounds every reason before the insert: plan_outcomes refuses a longer one and an
// empty stop's, and the plan would stay open and hold the queue.
type boundedStore struct{ Store }

// EndPlan ends the plan with its reason bounded, and a stop without one with NoReason.
func (b boundedStore) EndPlan(ctx context.Context, planID, outcome, reason string) error {
	reason = boundReason(reason)
	if outcome == "stopped" && reason == "" {
		reason = NoReason
	}
	return b.Store.EndPlan(ctx, planID, outcome, reason)
}
