// Package position derives where a task stands in its workflow. The derivation is the only
// representation of that position: there is no cursor and no stored workflow state. It reads the
// task's settled attempts, one per phase in ordinal order (one attempt per agent phase, and a phase
// that does not pass ends the workflow with no retry), and their immutable verdicts. It does no
// I/O.
package position

import "fmt"

// Phase is one settled attempt of the task, as the settled read port gives it.
type Phase struct {
	Ordinal   int // the attempt's ordinal in its task, from 1: the step it ran
	AttemptID string
	Status    string // succeeded | failed | errored
	Verdict   string // the verifier's outcome: pass | fail | error, or "" when it has none yet
	// What the next phase is bound to: the attempt's final commit, and the snapshot digest its verdict
	// recorded; "" when it has none.
	FinalCommit, SnapshotDigest string
}

// State is a task's derived state.
type State string

const (
	// Fresh: no phase ran; the first step is next.
	Fresh State = "fresh"
	// Interrupted: every phase so far passed and the workflow has steps left (68a-3, "interrupted
	// after phase k"). It continues only on an explicit run of the task.
	Interrupted State = "interrupted"
	// Complete: every step ran and passed.
	Complete State = "complete"
	// Failed: the last phase did not pass; no step of the task ever starts again.
	Failed State = "failed"
	// Unverified: the last phase succeeded and has no verdict yet; the recovery at engine start
	// verifies it (63c-2, 68a-2). Nothing starts after it until it has one.
	Unverified State = "unverified"
)

// Position is a task's derived state: Done phases passed, and Next is the step to run (from 1),
// or 0 when no step may start.
type Position struct {
	State      State
	Done, Next int
	Reason     string
}

// Derive derives the position of a task whose workflow has steps steps from its settled phases,
// in ordinal order. A history that no workflow can produce (a phase after one that did not pass
// or has no verdict, a gap, a duplicate, more phases than steps, an unknown status or verdict) is
// an error, never a position: it would mean a skipped, duplicated or retried phase.
func Derive(steps int, phases []Phase) (Position, error) {
	if steps < 1 {
		return Position{}, fmt.Errorf("position: the workflow has %d steps", steps)
	}
	if len(phases) > steps {
		return Position{}, fmt.Errorf("position: %d phases for a workflow of %d steps", len(phases), steps)
	}
	for i, p := range phases {
		step := i + 1
		if p.Ordinal != step {
			return Position{}, fmt.Errorf("position: attempt %s has ordinal %d where step %d belongs", p.AttemptID, p.Ordinal, step)
		}
		end, err := ended(p)
		if err != nil {
			return Position{}, err
		}
		if end == nil {
			continue
		}
		if step != len(phases) {
			return Position{}, fmt.Errorf("position: step %d ran after step %d (attempt %s) had ended the workflow", step+1, step, p.AttemptID)
		}
		end.Done = i
		return *end, nil
	}
	if len(phases) == steps {
		return Position{State: Complete, Done: steps}, nil
	}
	if len(phases) == 0 {
		return Position{State: Fresh, Next: 1}, nil
	}
	return Position{State: Interrupted, Done: len(phases), Next: len(phases) + 1}, nil
}

// ended says how phase p ends the workflow: nil when it passed and the next step may follow.
func ended(p Phase) (*Position, error) {
	switch p.Status {
	case "failed", "errored":
		return &Position{State: Failed, Reason: fmt.Sprintf("step %d (attempt %s) %s", p.Ordinal, p.AttemptID, p.Status)}, nil
	case "succeeded":
	default:
		return nil, fmt.Errorf("position: attempt %s has status %q", p.AttemptID, p.Status)
	}
	switch p.Verdict {
	case "pass":
		return nil, nil
	case "":
		return &Position{State: Unverified, Reason: fmt.Sprintf("step %d (attempt %s) has no verdict yet", p.Ordinal, p.AttemptID)}, nil
	case "fail", "error":
		return &Position{State: Failed, Reason: fmt.Sprintf("step %d (attempt %s) has verdict %s", p.Ordinal, p.AttemptID, p.Verdict)}, nil
	}
	return nil, fmt.Errorf("position: attempt %s has verdict %q", p.AttemptID, p.Verdict)
}
