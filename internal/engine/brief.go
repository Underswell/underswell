package engine

import (
	"context"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/product"
	"underswell/internal/settled"
)

// recordBrief records the phase's brief for a product that has one: after the pin and the starting
// tree and before the agent, the product's encoder gets the task's input, the attempt's own entries
// so far and the task's earlier phases read through the settled read port; the payload is decoded
// by the kind's strict decoder and appended. A brief that cannot be built or recorded errors the
// attempt here, so no agent starts.
func (e *Engine) recordBrief(ctx context.Context, a *attempt) error {
	b := a.prod.Brief
	if b == nil {
		return nil
	}
	preds, err := settled.Predecessors(ctx, e.cfg.VerdictReads, a.task.ID, a.step)
	if err != nil {
		return err
	}
	facts := product.BriefFacts{
		AttemptID: a.id, Step: a.step, BaseCommit: a.task.BaseCommit, Input: slices.Clone(a.task.ProductInput),
		Records: slices.Clone(a.records), Predecessors: preds,
	}
	if b.Encode == nil && b.Prompt != nil { // a prompt-only brief records no entry
		a.preamble, err = b.Prompt(facts)
		return err
	}
	raw, err := b.Encode(facts)
	if err != nil {
		return err
	}
	if b.Prompt != nil {
		if a.preamble, err = b.Prompt(facts); err != nil {
			return err
		}
	}
	if err := a.decode(b.Kind, raw); err != nil {
		return err
	}
	entry, err := evidence.NewEntry(b.Kind, b.Subject, raw)
	if err != nil {
		return err
	}
	return e.appendRecord(ctx, a, entry)
}

// appendRecord appends an entry of the attempt (the pin, the starting tree and the brief before
// the agent; the evidence after it) and keeps it, with its identity, for the entries built after
// it. Its revision is the one the ledger assigns: 1 for the first entry of a subject, one more for
// each earlier one.
func (e *Engine) appendRecord(ctx context.Context, a *attempt, entry evidence.Entry) error {
	entry, err := e.faultEntry(a, entry) // the e2e build's W row hook only
	if err != nil {
		return err
	}
	if err := e.cfg.Ledger.Append(ctx, a.id, entry); err != nil {
		return err
	}
	rev := 1
	for _, r := range a.records {
		if r.Subject == entry.Subject {
			rev++
		}
	}
	a.records = append(a.records, product.Record{
		EntryRef: product.EntryRef{AttemptID: a.id, Kind: entry.Kind, Subject: entry.Subject, Digest: entry.Digest, Revision: rev},
		Payload:  slices.Clone(entry.Payload),
	})
	return nil
}
