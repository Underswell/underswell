package engine

import (
	"context"
	"fmt"
	"strings"

	"underswell/internal/evidence"
	"underswell/internal/position"
	"underswell/internal/product"
)

// ranDynamically says whether a task's earlier phases ran on a recorded toolchain: the task is dynamic when any of them
// recorded a toolchain resolution or a dependency preparation, and static when none did. A task stays what its first
// phase made it, whatever the dynamic setting is at the time of a later phase. Every earlier phase's ledger is read and
// checked against its verdict (settledLedger), none skipped once one shows the task is dynamic.
func (e *Engine) ranDynamically(ctx context.Context, earlier []position.Phase) (bool, error) {
	if e.cfg.VerdictReads == nil {
		return false, nil
	}
	dynamic := false
	for _, ph := range earlier {
		recs, err := e.settledLedger(ctx, ph.AttemptID)
		if err != nil {
			return false, err
		}
		for _, r := range recs {
			if r.Kind == evidence.KindToolchainResolution || r.Kind == evidence.KindDependencyPreparation {
				dynamic = true
			}
		}
	}
	return dynamic, nil
}

// phaseProduct is the product of the next phase of a task, and whether that phase runs static. The first phase and a
// dynamic task's later phases run the dynamic form of a product whose profile names a toolchain ecosystem; a later
// phase of a task that started static runs the product as it is (it has no record to take and nothing to prepare). A
// dynamic task met with the dynamic sandbox off is refused by name here, before its attempt is opened: an attempt
// errored by the refusal would end the task for good, and the operator can still turn the mode back on and continue it.
// A task that started static is also refused here when the server's default image is the core image (B2a): the fixed
// image it ran on had its toolchain, the core image has none, and the attempt would start without it. That holds for
// every product with an ecosystem, also a go or rust product this server does not route (--dynamic-go off).
func (e *Engine) phaseProduct(ctx context.Context, task Task, next int, phases []position.Phase) (p product.Product, static bool, err error) {
	if p, err = e.productOf(task); err != nil || next <= 1 || len(phases) < next-1 {
		return p, false, err
	}
	base, err := e.products().SelectStored(e.cfg.Stored, task.ProductInput)
	if err != nil {
		return p, false, err
	}
	if e.cfg.Dynamic.ecosystem(base) == "" {
		if product.EcosystemOf(base) != "" && e.cfg.Dynamic.coreIsDefault(e.cfg.SandboxImage) {
			return p, false, coreDefaultRefusal(task)
		}
		return p, false, nil
	}
	dyn, err := e.ranDynamically(ctx, phases[:next-1])
	switch {
	case err != nil:
		return p, false, err
	case !dyn && e.cfg.Dynamic.coreIsDefault(e.cfg.SandboxImage):
		return p, false, coreDefaultRefusal(task)
	case !dyn:
		return base, true, nil
	case e.cfg.Dynamic == nil:
		return p, false, fmt.Errorf("engine: task %s: %w", task.ID,
			phaseRefusal("an earlier phase of the task ran on a recorded toolchain and the dynamic sandbox is off; turn it on to continue the task"))
	}
	return p, false, nil
}

// coreIsDefault says whether image, the server's default image, is the core image, whatever form names it (B2a). Every
// form the server accepts is resolved to one comparable identity: a reference by digest has the manifest digest of the
// core reference (--core-image), whatever registry or mirror names it; an image id (sha256:<64 hex>, or the 64 hex) is
// the id the daemon holds for the core image (CoreID); any other form (a tag, a short id) was resolved by the server to
// the daemon's id for it (DefaultID) when it started. False when this server has no dynamic sandbox.
func (d *Dynamic) coreIsDefault(image string) bool {
	if d == nil {
		return false
	}
	id := image
	if !strings.HasPrefix(id, "sha256:") {
		id = "sha256:" + id
	}
	return SameImageDigest(image, d.CoreRef) || id == d.CoreID || (d.DefaultID != "" && d.DefaultID == d.CoreID)
}

// coreDefaultRefusal is the refusal of a task that started on the server's fixed image when the default image is now the core image.
func coreDefaultRefusal(task Task) error {
	return fmt.Errorf("engine: task %s: %w", task.ID, phaseRefusal(
		"an earlier phase of the task ran on the server's fixed image, and the server's default image is now the core image, which has none of the toolchains it ran on"))
}
