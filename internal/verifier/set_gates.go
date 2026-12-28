package verifier

import (
	"context"
	"slices"
	"strings"

	"underswell/internal/product"
	"underswell/internal/settled"
	"underswell/internal/storage"
)

// applySetGates applies each of the product's set gates that the step names, in the product's
// order, to the bounded settled set of the attempt: its own ledger, every earlier phase of its task
// with its verdict, read through the settled read port by the trusted adapter, and the re-run (nil
// when none completed) with the engine binary's digest. A set that cannot be read, or an unread
// binary digest, is an infrastructure failure: no set gate judges and the verdict is an error.
func (vf *Verifier) applySetGates(ctx context.Context, j *judgment, a storage.SettledAttempt, recs []storage.LedgerRecord, names []string, rerun *product.RerunFacts) {
	if len(names) == 0 {
		return
	}
	preds, err := settled.Predecessors(ctx, vf.cfg.Settled, a.TaskID, a.Ordinal)
	if err != nil {
		j.problem("set gates: %v", err)
		return
	}
	if rerun != nil {
		if rerun.BinaryDigest = vf.cfg.BinaryDigest(); rerun.BinaryDigest == "" {
			j.problem("set gates: the engine binary's digest was not read")
			return
		}
	}
	facts := product.SetFacts{
		TaskID:       a.TaskID,
		Phase:        product.SettledPhase{AttemptID: a.ID, Ordinal: a.Ordinal, Status: a.Status, FinalCommit: a.FinalCommit, Records: settled.Records(a.ID, recs)},
		Predecessors: preds,
		Rerun:        rerun,
	}
	var failed []GateResult
	for _, g := range j.p.SetGates {
		if !slices.Contains(names, g.Name) {
			continue
		}
		jg := g.Judge(facts)
		res := GateResult{Gate: g.Name, Passed: jg.Passed, Reason: jg.Reason}
		if !res.Passed {
			failed = append(failed, res)
		}
		j.gates = append(j.gates, res)
	}
	j.failSetGates(failed)
}

// failSetGates adds one failure to the verdict's reason for each distinct reason of the failed set gates, in the order the
// reasons first appear: "gate NAME: REASON", or "gates NAME, NAME: REASON" when several gates failed with the same reason
// (a settled set no gate could read fails every gate with the one text). Each gate's own result is kept as it is.
func (j *judgment) failSetGates(failed []GateResult) {
	var reasons []string
	by := map[string][]string{}
	for _, g := range failed {
		if by[g.Reason] == nil {
			reasons = append(reasons, g.Reason)
		}
		by[g.Reason] = append(by[g.Reason], g.Gate)
	}
	for _, reason := range reasons {
		if len(by[reason]) == 1 {
			j.fail("gate %s: %s", by[reason][0], reason)
			continue
		}
		j.fail("gates %s: %s", strings.Join(by[reason], ", "), reason)
	}
}
