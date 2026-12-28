// Package record is the UW Vessel runner's durable slot record: one state/active.json for the whole
// runner, written atomically, locked by flock.
package record

// Phases of the slot. An absent record is idle; any phase before Delivered holds the slot.
const (
	ClaimIntent  = "claim_intent"
	Assigned     = "assigned"
	LaunchIntent = "launch_intent"
	Started      = "started"
	ResultSealed = "result_sealed"
	Delivered    = "delivered"
)

// Step is one step as the record knows it: launched (launch_intent written), started with its pid
// and the start time of /proc/<pid>/stat field 22, and done with its exit and duration.
type Step struct {
	N              int
	Launched, Done bool
	PID            int
	StartTime      uint64
	Exit           *int
	DurationMillis int64
}

// State is the slot. ConnID names the one connection the record talks to; Blocked holds the reason
// discovery stopped (a disagreement, a pin mismatch, an abandoned result); TerminationUnconfirmed
// holds the slot until resolve.
type State struct {
	ConnID, Phase, ClaimID, ExecutionID, SpecDigest string
	Steps                                           []Step
	ResultDigest, AckID                             string
	TerminationUnconfirmed                          bool
	Blocked                                         string
}

var phases = []string{ClaimIntent, Assigned, LaunchIntent, Started, ResultSealed, Delivered}

// Known reports a phase of this package.
func Known(phase string) bool {
	for _, p := range phases {
		if p == phase {
			return true
		}
	}
	return false
}

// StepRunning reports whether the phase may have a step process: launch_intent or started.
func (s State) StepRunning() bool { return s.Phase == LaunchIntent || s.Phase == Started }
