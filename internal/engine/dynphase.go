package engine

import (
	"context"

	"underswell/internal/evidence"
)

// phaseRecord is the toolchain resolution and the dependency preparation the predecessor recorded, each with its entry:
// exactly one of each, from a ledger its verdict judged (settledLedger), whole (the entry made again from the stored payload
// has the stored digest) and decoded.
func (e *Engine) phaseRecord(ctx context.Context, a *attempt) (res evidence.ToolchainResolution, dep evidence.DependencyPreparation, entries []evidence.Entry, err error) {
	if a.from == "" || e.cfg.VerdictReads == nil {
		return res, dep, nil, phaseRefusal("phase %d has no predecessor attempt to take the toolchain from", a.step)
	}
	recs, err := e.settledLedger(ctx, a.from)
	if err != nil {
		return res, dep, nil, err
	}
	var resEntry, depEntry evidence.Entry
	nres, ndep := 0, 0
	for _, r := range recs {
		if r.Kind != evidence.KindToolchainResolution && r.Kind != evidence.KindDependencyPreparation {
			continue
		}
		en, err2 := evidence.NewEntry(r.Kind, r.Subject, r.Payload)
		if err2 != nil || en.Digest != r.Digest {
			return res, dep, nil, phaseRefusal("the %s entry of attempt %s does not match its digest", r.Kind, a.from)
		}
		if r.Kind == evidence.KindToolchainResolution {
			nres, resEntry = nres+1, en
			res, err = evidence.DecodeToolchainResolution(r.Payload)
		} else {
			ndep, depEntry = ndep+1, en
			dep, err = evidence.DecodeDependencyPreparation(r.Payload)
		}
		if err != nil {
			return res, dep, nil, phaseRefusal("the %s entry of attempt %s does not decode: %v", r.Kind, a.from, err)
		}
	}
	if nres != 1 || ndep != 1 {
		return res, dep, nil, phaseRefusal("attempt %s recorded %d toolchain resolutions and %d dependency preparations, one of each is required", a.from, nres, ndep)
	}
	return res, dep, []evidence.Entry{resEntry, depEntry}, nil
}
