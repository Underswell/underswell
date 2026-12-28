package engine

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/prep"
	"underswell/internal/storage"
)

// phaseRefusal is the named refusal of a later phase whose predecessor's toolchain record is absent or does not
// match: it fails closed and names what is wrong.
func phaseRefusal(format string, args ...any) error {
	return refuse(prep.Diagnostic{Name: "phase-toolchain-refused", Stage: prep.StageResolve,
		Text: fmt.Sprintf(format, args...) + "; a later phase runs only on the toolchain its predecessor recorded"})
}

// settledLedger is the ledger of a settled attempt, taken only when it is the one the attempt's verdict judged: the
// digest of the evidence set must be the verdict's (storage.EvidenceDigest), so that a ledger from which entries were
// removed or in which others were put is refused by name (the task's mode is read from these ledgers).
func (e *Engine) settledLedger(ctx context.Context, id string) ([]storage.LedgerRecord, error) {
	recs, err := e.cfg.VerdictReads.Ledger(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the ledger of attempt %s: %w", id, err)
	}
	v, err := e.cfg.VerdictReads.Verdict(ctx, id)
	if errors.Is(err, storage.ErrNoVerdict) {
		return nil, phaseRefusal("attempt %s has no verdict to check its ledger against", id)
	}
	if err != nil {
		return nil, fmt.Errorf("read the verdict of attempt %s: %w", id, err)
	}
	if got := storage.EvidenceDigest(recs); got != v.EvidenceDigest {
		return nil, phaseRefusal("the ledger of attempt %s is not the one its verdict judged (digest %.19s, the verdict has %.19s)", id, got, v.EvidenceDigest)
	}
	return recs, nil
}
