package engine

import (
	"context"
	"encoding/json"

	"underswell/internal/evidence"
)

// recordPatch records the patch read before the teardown as the attempt's failed-patch entry, last, when the attempt failed or
// errored. An attempt that passes records nothing; a ledger that refuses the entry errors the attempt.
func (e *Engine) recordPatch(ctx context.Context, a *attempt) {
	if a.patch == nil || (a.reason == "" && !a.errored) {
		return
	}
	raw, err := json.Marshal(a.patch.payload())
	var entry evidence.Entry
	if err == nil {
		entry, err = evidence.NewEntry(KindFailedPatch, SubjectFailedPatch, raw)
	}
	if err == nil {
		err = e.appendRecord(ctx, a, entry)
	}
	if err != nil {
		a.problem("ledger: %s %s: %v", KindFailedPatch, SubjectFailedPatch, err)
	}
}
