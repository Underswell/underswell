package engine

import (
	"context"

	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// reverify is the recovery's verification of a settled attempt with a snapshot and no verdict
// (63c-2). A verification that wrote no verdict (a re-run cut by a stop) leaves the attempt's
// verifier container, and the verifier refuses to start over an existing one, which would be a
// final "error" verdict. So the leftover is removed first, through the one cleanup tool; the
// snapshot volume stays for the verifier. The recovery is the last judge: its re-run is final
// (product.FinalRerun), so a re-run cut here is an "error" verdict, never a start that fails for
// ever.
func (e *Engine) reverify(ctx context.Context, id string) (storage.Verdict, error) {
	e.cfg.Sandboxes.Remove(ctx, id, "rm", "--force", "--volumes", sandbox.VerifierContainer(id))
	return e.cfg.Verifier.Verify(product.FinalRerun(ctx), id)
}
