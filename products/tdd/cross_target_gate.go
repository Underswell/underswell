package tdd

import (
	"strings"

	"underswell/internal/product"
)

// crossTargetReason is the reason of the TDD gates for a run with the driver's cross-target package: its test step
// passed, but the tree does not type-check under a GOOS it names. The reason names that GOOS and go vet's first line;
// it is not a test failure. It is "" for a run with no such package.
func crossTargetReason(p Payload) string {
	for _, pkg := range p.FailedPackages {
		if rest, ok := strings.CutPrefix(pkg, CrossTargetPackage); ok {
			return "the cross-target does not compile: " + rest + " (GREEN also type-checks every GOOS the tree names)"
		}
	}
	return ""
}

// crossTargetFirst is the gate judge g, which first fails such a run with its crossTargetReason.
func crossTargetFirst(g func(product.Evidence) product.Judgment) func(product.Evidence) product.Judgment {
	return func(ev product.Evidence) product.Judgment {
		if p, err := Decode(ev.Payload); err == nil && crossTargetReason(p) != "" {
			return product.Judgment{Reason: crossTargetReason(p)}
		}
		return g(ev)
	}
}

// crossTargetPhase is the phase gate judge g, which first fails such a run of the judged phase with its reason.
func crossTargetPhase(g func(PhaseSet) product.Judgment) func(PhaseSet) product.Judgment {
	return func(s PhaseSet) product.Judgment {
		if r := crossTargetReason(s.Phase.Result); r != "" {
			return product.Judgment{Reason: r}
		}
		return g(s)
	}
}
