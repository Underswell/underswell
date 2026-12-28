package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// recordObservation records the phase's observation for a product that has one, as the attempt's last entry: the
// product's encoder gets the step, every entry of the attempt with its identity and the kept standard output of
// each product tool that ran on the final commit; the payload is decoded by the kind's strict decoder and
// appended. An attempt with no snapshot records none. An encoder error that wraps product.ErrNotObserved fails
// the attempt; any other failure errors it. Then, for a product whose Explain asked, the note on the final
// commit's change is recorded first and named in the reason.
func (e *Engine) recordObservation(ctx context.Context, a *attempt) {
	o := a.prod.Observation
	if o == nil || a.snapshot == nil {
		return
	}
	raw, err := o.Encode(observationFacts(a))
	if errors.Is(err, product.ErrNotObserved) {
		if a.explained != nil {
			if text, ok := e.recordNote(ctx, a); ok {
				err = fmt.Errorf("%w; %s", err, text)
			}
		}
		a.fail("observation: %v", err)
		return
	}
	if err == nil {
		err = a.decode(o.Kind, raw)
	}
	var entry evidence.Entry
	if err == nil {
		entry, err = evidence.NewEntry(o.Kind, o.Subject, raw)
	}
	if err != nil {
		a.problem("observation: %v", err)
		return
	}
	if err := e.appendRecord(ctx, a, entry); err != nil {
		a.problem("ledger: %s %s: %v", entry.Kind, entry.Subject, err)
	}
}
