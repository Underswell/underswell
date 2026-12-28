package tdd

import (
	"bytes"
	"fmt"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// OwnerLimitNoSpace is the owner limit of a run whose kept output says "no space left on device". A tool container
// writes only to its /tmp and its data tmpfs, so such a write hit a resource limit of the installation; like the other
// owner limits it goes back to the owner.
const OwnerLimitNoSpace = "no-space"

// NoSpaceReason is the reason of the TDD gates for a run that did not exit 0 and hit OwnerLimitNoSpace: a resource
// limit, not a test result, so its failing tests and packages are not named.
const NoSpaceReason = "the run ran out of space in its container (no space left on device in /tmp or the data tmpfs): a resource limit of the installation, not a test result"

// NoSpaceRemedy is how the owner raises the /tmp: the installation's tmp limit. A product's own /tmp (GoToolTmp) is the
// larger of the two, so only a larger value helps.
const NoSpaceRemedy = "to raise the /tmp, record a larger tmp with underswell limits (tmp=<size> and the other limits as they are, then underswell down and underswell up), which is the server flag --sandbox-tmp-size; with the data tmpfs it stays under the memory limit"

// noSpaceReason is NoSpaceReason with the sizes the run's container had (pin 3 and 4 fields) and NoSpaceRemedy.
func noSpaceReason(p Payload) string {
	r := NoSpaceReason
	if p.TmpfsLimitBytes > 0 {
		r += fmt.Sprintf("; its container had a /tmp of %d MiB and a data tmpfs of %d MiB", p.TmpfsLimitBytes>>20, p.DataTmpfsLimitBytes>>20)
	}
	return r + "; " + NoSpaceRemedy
}

var noSpace = []byte("no space left on device")

// noSpaceIn reports whether the kept stdout or stderr of res says there was no space left, in any letter case.
func noSpaceIn(res sandbox.ExecResult) bool {
	return bytes.Contains(bytes.ToLower(res.Stdout), noSpace) || bytes.Contains(bytes.ToLower(res.Stderr), noSpace)
}

// noSpaceHit is a run that did not exit 0 and hit OwnerLimitNoSpace.
func noSpaceHit(p Payload) bool {
	if p.ExitCode == 0 {
		return false
	}
	for _, l := range p.OwnerLimits {
		if l == OwnerLimitNoSpace {
			return true
		}
	}
	return false
}

// noSpaceFirst is the gate judge g, which first fails such a run with noSpaceReason.
func noSpaceFirst(g func(product.Evidence) product.Judgment) func(product.Evidence) product.Judgment {
	return func(ev product.Evidence) product.Judgment {
		if p, err := Decode(ev.Payload); err == nil && noSpaceHit(p) {
			return product.Judgment{Reason: noSpaceReason(p)}
		}
		return g(ev)
	}
}

// noSpacePhase is the phase gate judge g, which first fails such a run of the judged phase with noSpaceReason.
func noSpacePhase(g func(PhaseSet) product.Judgment) func(PhaseSet) product.Judgment {
	return func(s PhaseSet) product.Judgment {
		if noSpaceHit(s.Phase.Result) {
			return product.Judgment{Reason: noSpaceReason(s.Phase.Result)}
		}
		return g(s)
	}
}
