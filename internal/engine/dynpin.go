package engine

import (
	"fmt"

	"underswell/internal/toolchain"
)

// PinRefusal is ImageRefusal for the policy's pinned mode (design draft 106, 145 and 426): while the policy says
// 'pinned on', a task whose needed image has no pin is refused by name, with no container started.
func PinRefusal(pol *toolchain.Policy, pl DynPlan) error {
	if pol == nil || !pol.Pinned {
		return nil
	}
	for _, img := range append([]toolchain.Image{pl.Base}, pl.Runtimes...) {
		if img.Pin == "" {
			return fmt.Errorf("engine: pinned mode: %s %s has no pin in the toolchain policy, so the task is refused", img.Ecosystem, img.Version)
		}
	}
	return nil
}
