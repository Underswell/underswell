package wire

import (
	"errors"
	"fmt"
)

var runnerOutcomes = []string{Completed, RejectedInput, NotExecuted, Cancelled, TimedOut, Interrupted}

// Check refuses a result that does not belong to x or is not sealed after a confirmed termination,
// and a manifest that does not list every expected artifact exactly once, present with its size and
// sha256 or missing with its reason.
func (r Result) Check(x Execution) error {
	known := false
	for _, o := range runnerOutcomes {
		known = known || r.Outcome == o
	}
	switch {
	case r.Protocol != Protocol:
		return fmt.Errorf("vessel: protocol %d is not %d", r.Protocol, Protocol)
	case r.ExecutionID != x.ExecutionID || r.ClaimID != x.ClaimID:
		return errors.New("vessel: the result names another execution or claim")
	case !known:
		return fmt.Errorf("vessel: outcome %q is not a runner outcome", r.Outcome)
	case r.Termination != Confirmed:
		return errors.New("vessel: a result is sealed only after a confirmed termination")
	case len(r.Artifacts) != len(x.ExpectedArtifacts):
		return errors.New("vessel: the manifest does not list every expected artifact once")
	case len(r.Reason) > 4096:
		return errors.New("vessel: the reason is longer than 4096 bytes")
	}
	listed := map[string]bool{}
	for _, a := range r.Artifacts {
		if listed[a.Path] {
			return fmt.Errorf("vessel: artifact %s is listed twice", a.Path)
		}
		listed[a.Path] = true
		switch {
		case a.Status == Present && (!IsSHA256(a.SHA256) || a.Size < 0 || a.MissingReason != ""):
			return fmt.Errorf("vessel: present artifact %s needs its size and sha256", a.Path)
		case a.Status == Missing && a.MissingReason != ProducingStepNotRun && a.MissingReason != NotProduced:
			return fmt.Errorf("vessel: missing artifact %s needs its reason", a.Path)
		case a.Status != Present && a.Status != Missing:
			return fmt.Errorf("vessel: artifact %s has status %q", a.Path, a.Status)
		}
	}
	for _, e := range x.ExpectedArtifacts {
		if !listed[e.Path] {
			return fmt.Errorf("vessel: expected artifact %s is not in the manifest", e.Path)
		}
	}
	return nil
}
