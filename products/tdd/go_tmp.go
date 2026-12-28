package tdd

import (
	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// GoToolTmp is the /tmp of the sandbox and verifier containers of every product that runs the Go observer, the one-step
// product, the TDD workflow and the Sounder. The build cache, the build directories, the seeded module cache and the
// git copy all live there: Underswell's own suite peaked at 758.8 MiB of the 768 MiB /tmp and WIN2R's at 700.8 MiB.
// 1024 MiB with the 384 MiB data tmpfs leaves 640 MiB of the 2 GiB memory, which is unchanged, for the processes (the
// suite's measured peak: under 500 MiB). The language profiles keep the installation's. Measured again, cold, in the
// approved image with the engine's flags, on the predicted main of 2026-12-12: 821.6 MiB at /tmp 1024m and at 1536m
// (80% of 1024 MiB, under the 85% line of 343), the container's memory peak 1436 MiB of 2 GiB. A run that outgrows it
// gets noSpaceReason.
const GoToolTmp = "1024m"

// observe is the Go observer's Result function: its payload names the Go /tmp.
func observe(commit string, res sandbox.ExecResult) (product.Output, error) {
	return observeIn(commit, res, GoToolTmp)
}
