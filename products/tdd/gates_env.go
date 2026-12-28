package tdd

import "fmt"

// The observer-pinned gate for a remote pin. A remote pin names the approved environment row and three digests in place
// of an image; the gate compares the phase's and the re-run's measured digests with the initial pin's.

// isRemote says the pin is of the remote form: it names an environment row or one of the three digests.
func (p ObserverPin) isRemote() bool {
	return p.EnvironmentRow != "" || p.IdentityDigest != "" || p.EnvironmentDigest != "" || p.CommandDigest != ""
}

// remoteDiff names each remote field of b that differs from a, with both values.
func remoteDiff(a, b ObserverPin) []string {
	var out []string
	if a.EnvironmentRow != b.EnvironmentRow {
		out = append(out, fmt.Sprintf("environment row %q, initially %q", b.EnvironmentRow, a.EnvironmentRow))
	}
	if a.IdentityDigest != b.IdentityDigest {
		out = append(out, fmt.Sprintf("identity digest %s, initially %s", b.IdentityDigest, a.IdentityDigest))
	}
	if a.EnvironmentDigest != b.EnvironmentDigest {
		out = append(out, fmt.Sprintf("environment digest %s, initially %s", b.EnvironmentDigest, a.EnvironmentDigest))
	}
	if a.CommandDigest != b.CommandDigest {
		out = append(out, fmt.Sprintf("command digest %s, initially %s", b.CommandDigest, a.CommandDigest))
	}
	return out
}

// remoteMeasured compares the environment digest that the phase's run and the verifier's re-run measured with the initial pin's. A pin of
// the image form has no such digest, so a result that carries one is a mixed record; a remote pin needs both runs and both must match.
func remoteMeasured(initial ObserverPin, s PhaseSet, ps *problems) {
	verify, ran := "", s.Rerun != nil
	if ran {
		verify = s.Rerun.Result.EnvironmentDigest
	}
	phase := s.Phase.Result.EnvironmentDigest
	if !initial.isRemote() {
		if phase != "" {
			ps.add("the phase's result names the environment digest %s under an image pin", phase)
		}
		if verify != "" {
			ps.add("the re-run's result names the environment digest %s under an image pin", verify)
		}
		return
	}
	if !ran {
		ps.add("no re-run measured the environment of the initial pin")
	}
	if phase != initial.EnvironmentDigest {
		ps.add("the phase's run measured environment %q, the initial pin's is %s", phase, initial.EnvironmentDigest)
	}
	if ran && verify != initial.EnvironmentDigest {
		ps.add("the re-run measured environment %q, the initial pin's is %s", verify, initial.EnvironmentDigest)
	}
}
