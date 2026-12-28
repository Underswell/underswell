// Package sequencer is the Planner sequencer. It runs inside the engine process at the engine's four
// events, never by polling: it registers each landed plan and creates its entries one at a time, each
// at the previous entry's Land. It imports no product: a plan is read from its approved review
// artifact and decoded by the core plan format.
package sequencer

import (
	"fmt"

	"underswell/internal/storage"
)

// The kinds of Action.
const (
	Create = "create"
	Wait   = "wait"
	Stop   = "stop"
	Done   = "done"
)

// Try is one entry try as the settled records show it.
type Try struct {
	Try      int
	TaskID   string
	Attempt  string // the task's last settled attempt: "" (none yet), succeeded, failed or errored
	Verdict  string // that attempt's verdict outcome: "" (none yet), pass, fail or error
	Decision string // the task's decision: "", approve or reject
	Landing  string // the decision's landing result: "", landed or refused
	Landed   string // the landed commit, when Landing is landed
	Conflict string // lanes B: the conflicted paths of the followed rebuild's replay, "" when it did not conflict

	rebuild storage.Rebuild // lanes B: the record of the rebuild the try follows (rebuild_follow.go); zero for its own task
}

// EntryState is one entry of the plan's chain and its tries, in order.
type EntryState struct {
	Label string
	Tries []Try
}

// Action is the plan's next step. A create names the entry, the try and the base.
type Action struct {
	Kind, Entry string
	Try         int
	Base        string
	Reason      string // a stop's reason; a create's after a rebuild conflict
}

// Next is the plan's next action; planCommit is the plan's own landed commit, the base of the first
// entry. SQ4b: each entry at the previous entry's Land. (checked)
func Next(planCommit string, entries []EntryState) Action {
	base := planCommit
	for _, entry := range entries {
		if len(entry.Tries) == 0 {
			return Action{Kind: Create, Entry: entry.Label, Try: 1, Base: base}
		}
		lastTry := entry.Tries[len(entry.Tries)-1]
		switch {
		case lastTry.Landing == "landed":
			base = lastTry.Landed
			continue
		case lastTry.Landing == "refused", lastTry.Decision == "reject":
			break
		case lastTry.Decision == "approve":
			return Action{Kind: Wait}
		case lastTry.Attempt == "succeeded" && lastTry.Verdict != "" && lastTry.Verdict != "pass":
			// SEQFIX: a settled phase whose verdict is not pass ends its task's workflow (no retry), so the
			// try can never be approved.
			return Action{Kind: Stop, Reason: fmt.Sprintf("%s try %d not approvable (verdict %s)", entry.Label, lastTry.Try, lastTry.Verdict)}
		case lastTry.Attempt == "", lastTry.Attempt == "succeeded":
			return Action{Kind: Wait}
		case lastTry.Attempt == "errored" && lastTry.Try == 1:
			return Action{Kind: Create, Entry: entry.Label, Try: 2, Base: base}
		case lastTry.Conflict != "" && lastTry.Try == 1:
			// A rebuild whose replay conflicted gives the entry one new try with the model on the new head,
			// recorded with the conflicted paths; a second end stops the plan.
			return Action{Kind: Create, Entry: entry.Label, Try: 2, Base: base, Reason: "rebuild conflict: " + lastTry.Conflict}
		case lastTry.Conflict != "":
			return Action{Kind: Stop, Reason: fmt.Sprintf("%s try %d stopped (rebuild conflict: %s)", entry.Label, lastTry.Try, lastTry.Conflict)}
		}
		return Action{Kind: Stop, Reason: fmt.Sprintf("%s try %d stopped", entry.Label, lastTry.Try)}
	}
	return Action{Kind: Done}
}
