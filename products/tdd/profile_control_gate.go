package tdd

import (
	"slices"

	"underswell/internal/product"
)

// GateControlFiles is the set gate of a profile's control files (rule 8, G5): in no phase is a control file or a
// symlink added, changed or removed, write paths included.
const GateControlFiles = "control-files"

// controlGate is the set gate GateControlFiles over the control patterns of a profile.
func controlGate(control []string, marks ...controlMark) product.SetGate {
	control = slices.Clone(control)
	return product.SetGate{Name: GateControlFiles, Judge: func(f product.SetFacts) product.Judgment {
		s, err := phaseSet(f)
		if err != nil {
			return product.Judgment{Reason: "settled set: " + err.Error()}
		}
		return controlFiles(s, control, marks...)
	}}
}
