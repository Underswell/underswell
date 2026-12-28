package api

// Validated issue REBUILT-SOURCE (owner rule 340): a stale approvable task rebuilt at the head read "approvable" for
// ever, as nothing linked it to its rebuild. Its reads now carry rebuilt_as, its newest rebuild task, and its displayed
// state is "rebuilt"; its state keeps its value (the lander reads it).

// StateRebuilt is the displayed state of an approvable task whose candidate was rebuilt.
const StateRebuilt = "rebuilt"

// displayState is "rebuilt" for an approvable task rebuilt as another, else the state.
func displayState(state, rebuiltAs string) string {
	if state == StateApprovable && rebuiltAs != "" {
		return StateRebuilt
	}
	return state
}

// DisplayState is the projection's displayed state.
func (v CandidateView) DisplayState() string { return displayState(v.State, v.RebuiltAs) }

// DisplayState is the row's displayed state.
func (t TaskRow) DisplayState() string { return displayState(t.State, t.RebuiltAs) }

// rebuiltAsJSON is a task's rebuilt_as: the rebuild task's ID, or null for none.
func rebuiltAsJSON(id string) any {
	if id == "" {
		return nil
	}
	return id
}

// DecisionRebuilt is a decision on a task whose candidate was rebuilt as RebuiltAs; nothing was written.
type DecisionRebuilt struct{ TaskID, RebuiltAs string }

func (e *DecisionRebuilt) Error() string {
	return "task " + e.TaskID + " was rebuilt as task " + e.RebuiltAs + ": decide on the rebuild task " + e.RebuiltAs
}
