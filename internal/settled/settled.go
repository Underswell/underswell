// Package settled is the trusted read adapter: it loads a task's earlier phases through the settled
// read port, each with its whole ledger and its immutable verdict, and hands them on as values. All
// its I/O is here; what it gives a product's encoder or gates is a bounded set of resolved values.
// It never reads a live attempt: the port does not see one.
package settled

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// Reads is the part of the settled read port the adapter uses. *storage.SettledReader is the real
// one.
type Reads interface {
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
	Ledger(ctx context.Context, attemptID string) ([]storage.LedgerRecord, error)
	Verdict(ctx context.Context, attemptID string) (storage.StoredVerdict, error)
}

// Predecessors is every phase of the task before step (from 1), settled, in order: phases 1 to
// step-1 must each be there. A phase that is missing, a ledger or a verdict that cannot be read, or
// a verdict the phase list names and the verdict read does not find is an error.
func Predecessors(ctx context.Context, r Reads, taskID string, step int) ([]product.SettledPhase, error) {
	out := []product.SettledPhase{}
	if step <= 1 {
		return out, nil
	}
	phases, err := r.Phases(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("read the phases of task %s: %w", taskID, err)
	}
	for k := 1; k < step; k++ {
		if k > len(phases) || phases[k-1].Ordinal != k {
			return nil, fmt.Errorf("phase %d of task %s is not settled", k, taskID)
		}
		p, err := phase(ctx, r, phases[k-1])
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// phase reads one settled phase's ledger and verdict.
func phase(ctx context.Context, r Reads, p position.Phase) (product.SettledPhase, error) {
	recs, err := r.Ledger(ctx, p.AttemptID)
	if err != nil {
		return product.SettledPhase{}, fmt.Errorf("read the ledger of attempt %s: %w", p.AttemptID, err)
	}
	out := product.SettledPhase{AttemptID: p.AttemptID, Ordinal: p.Ordinal, Status: p.Status, FinalCommit: p.FinalCommit, Records: Records(p.AttemptID, recs)}
	v, err := r.Verdict(ctx, p.AttemptID)
	switch {
	case errors.Is(err, storage.ErrNoVerdict) && p.Verdict == "":
	case err != nil:
		return product.SettledPhase{}, fmt.Errorf("read the verdict of attempt %s: %w", p.AttemptID, err)
	default:
		// A verdict has revision 1: the schema allows no other (migration 003).
		out.Verdict = &product.VerdictRef{AttemptID: v.AttemptID, Outcome: v.Outcome, Revision: 1, EvidenceDigest: v.EvidenceDigest, SnapshotDigest: v.SnapshotDigest}
	}
	return out, nil
}

// Records is an attempt's stored ledger as records, in order; never nil.
func Records(attemptID string, recs []storage.LedgerRecord) []product.Record {
	out := make([]product.Record, 0, len(recs))
	for _, r := range recs {
		out = append(out, product.Record{
			EntryRef: product.EntryRef{AttemptID: attemptID, Kind: r.Kind, Subject: r.Subject, Digest: r.Digest, Revision: r.Revision},
			Payload:  append([]byte(nil), r.Payload...),
		})
	}
	return out
}
