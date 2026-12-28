package api

import "underswell/internal/storage"

// Where a lane stands, derived from the stored records the sequencer reads. A lane is at the first entry of its oldest
// open plan whose try has not landed; its state is running, waiting (with a wait code) or attention (the sequencer
// stops the plan or makes one more try at its next step).

// PlanEntry is one entry of a plan as the sequencer decodes it: its label, the plan's lane ("" when the plan names
// none) and the entries of other plans, "<plan>/<label>", that land before it.
type PlanEntry struct {
	Label, Lane string
	After       []string
}

// Lane states and wait codes of GET /api/operations/lanes.
const (
	LaneRunning   = "running"
	LaneWaiting   = "waiting"
	LaneAttention = "attention"
	LaneUnknown   = "unreadable" // the plan does not decode: the sequencer stops it at its next step

	WaitAfter     = "after"      // a prerequisite entry of another plan has not landed
	WaitCapacity  = "capacity"   // every slot holds an entry until its Land
	WaitSwitchOff = "switch-off" // the Planner switch is off: nothing is created
	WaitCreate    = "create"     // the sequencer creates the entry at its next step
	WaitNextPhase = "next-phase" // a phase passed and the task's next phase has not started yet
	WaitVerdict   = "verdict"    // the final attempt waits for its verdict
	WaitReview    = "review"     // the candidate is approvable: it waits for a decision
	WaitLand      = "land"       // approved: it waits for its Land
	WaitPlanDone  = "plan-done"  // every entry landed: the sequencer ends the plan at its next step
)

// triedWork is the state and code of an entry try whose task reads v, and whether it landed.
func triedWork(v CandidateView) (state, code string, landed bool) {
	switch {
	case v.Landing != nil && v.Landing.Outcome == "landed":
		return "", "", true
	case v.State == StateRunning:
		return LaneRunning, "", false
	case v.Decision != nil && v.Decision.Action == "approve" && v.Landing == nil:
		return LaneWaiting, WaitLand, false
	case v.Decision != nil && v.Decision.Action == "approve":
		return LaneAttention, "land-refused", false
	case v.Decision != nil:
		return LaneAttention, "rejected", false
	case v.State == StateJudging:
		return LaneWaiting, WaitVerdict, false
	case v.State == StateApprovable:
		return LaneWaiting, WaitReview, false
	case v.Run != nil && v.Run.Status == "succeeded" && v.Run.Judgment != nil && v.Run.Judgment.Outcome == "pass" && v.Review == nil:
		return LaneWaiting, WaitNextPhase, false
	}
	return LaneAttention, "not-approvable", false
}

// untriedWait is the wait code of an entry with no try yet whose prerequisites landed: the switch first, then the
// capacity the sequencer allows (inFlight entries tried and not landed, against the engine's slots; one slot holds
// every lane), else the next step creates it.
func untriedWait(switchState string, inFlight, slots int) string {
	switch {
	case switchState != "on":
		return WaitSwitchOff
	case inFlight >= max(slots, 1):
		return WaitCapacity
	}
	return WaitCreate
}

// latestTry is the last try of label in tries (created in order), or false.
func latestTry(tries []storage.PlanEntryTask, label string) (storage.PlanEntryTask, bool) {
	var last storage.PlanEntryTask
	found := false
	for _, t := range tries {
		if t.Entry == label {
			last, found = t, true
		}
	}
	return last, found
}
