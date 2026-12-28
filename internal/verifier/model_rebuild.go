package verifier

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/storage"
)

// A rebuild task's attempt replays its source's commits with no model. Its model check is that no model ran: it settled
// with storage.RebuildModel and has no model-selection entry. Every other attempt keeps the model check.

// OneRun is the reason of a rebuild's passing verdict. A later rule changes this for rebuilds only: an attempt of a
// task with a rebuild record in which no model ran keeps check 63a (the snapshot digest) and is judged on its recorded
// observer result, with no start step and no second observer run; its verdict's agree stays null. Every attempt in
// which a model ran keeps the usual rule: two runs that agree.
const OneRun = "rebuild, no model ran: judged on the recorded observer result, not re-run"

// rebuildReads is the read of a task's rebuild record; *storage.SettledReader has it.
type rebuildReads interface {
	RebuildOf(ctx context.Context, taskID string) (storage.Rebuild, error)
}

var _ rebuildReads = (*storage.SettledReader)(nil)

// judgeModelOf is the model check of the attempt: a rebuild's when its task has a rebuild record, else judgeModel. A
// read port without the rebuild read, or a failed read, is an error of the record: the verdict is "error".
func (vf *Verifier) judgeModelOf(ctx context.Context, j *judgment, recs []storage.LedgerRecord, a storage.SettledAttempt, role string, b boundRevision) {
	rr, ok := vf.cfg.Settled.(rebuildReads)
	if !ok {
		j.problem("model check: the read port cannot read rebuild records")
		return
	}
	_, err := rr.RebuildOf(ctx, a.TaskID)
	switch {
	case errors.Is(err, storage.ErrNoRebuild):
		judgeModel(j, recs, a.Model, role, b)
		return
	case err != nil:
		j.problem("model check: read the rebuild record of task %s: %v", a.TaskID, err)
		return
	}
	if a.Model != storage.RebuildModel {
		j.fail("model check: a rebuild settled with model %s, not %s", a.Model, storage.RebuildModel)
		return
	}
	for _, r := range recs {
		if r.Kind == evidence.KindModelSelection {
			j.fail("model check: a rebuild has a model-selection entry: a model was selected")
			return
		}
	}
	j.rebuild = true
}

// oneRun judges a rebuild's recorded result alone: the kind's agreement of the recorded result with itself on the
// snapshot's commit keeps the checks of one side (its commit, no timeout, no truncation). With no second run to
// compare, a result that names its command must name the command of the product it is judged as.
func (j *judgment) oneRun(commit string, recorded json.RawMessage) {
	var ran struct{ Command []string } // the payload's "command": Unmarshal matches a field name in any case
	if err := json.Unmarshal(recorded, &ran); err != nil || (ran.Command != nil && !slices.Equal(ran.Command, j.p.Tools[0].Argv)) {
		j.fail("rebuild: the recorded result is not of the command of tool %s", j.p.Tools[0].Name)
		return
	}
	k, _ := j.kind(j.p.Tools[0].Kind)
	if a := k.Agree(commit, recorded, recorded); !a.Agree {
		j.fail("rebuild: the recorded result cannot be judged alone: %s", a.Reason)
		return
	}
	j.single = true
}
