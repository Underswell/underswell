package verifier

import (
	"strconv"

	"underswell/internal/evidence"
	"underswell/internal/models"
	"underswell/internal/storage"
)

// The model check. An attempt's model-selection entry must name the model it settled with, its
// product's key, its step's role and the revision its task binds, with that revision's entry; an
// attempt of a task that binds none names the unit flag. Only an attempt of a task that binds none
// may have no entry (one opened before the entry existed). A mismatch fails the verdict; two entries,
// or one that does not decode, are an error of the engine's record. A failed check does not stop the
// re-run.

// boundRevision is the revision an attempt's task binds; id 0 is none.
type boundRevision struct {
	id      int64
	digest  string
	entries []models.Entry
}

// judgeSelection compares the attempt's one decoded entry with its settled model (models.Answers: Copilot
// chooses for itself behind copilot/auto), its product's key, its step's role and the revision its task binds.
func judgeSelection(j *judgment, s evidence.ModelSelection, model, role string, b boundRevision) {
	if !models.Answers(s.Runtime, s.Model, model) {
		j.fail("model check: the entry names model %s, the attempt settled with %s", s.Model, model)
	}
	if s.Product != j.p.Key || s.Role != role {
		j.fail("model check: the entry names %s/%s, the step is %s/%s", s.Product, s.Role, j.p.Key, role)
	}
	if b.id == 0 {
		if s.Revision != evidence.UnitFlagRevision || s.Digest != "" {
			j.fail("model check: the task binds no revision and the entry names revision %s, digest %q", s.Revision, s.Digest)
		}
		return
	}
	if s.Revision != strconv.FormatInt(b.id, 10) || s.Digest != b.digest {
		j.fail("model check: the entry names revision %s, digest %s; the task binds %d, %s", s.Revision, s.Digest, b.id, b.digest)
		return
	}
	want := models.Entry{Runtime: s.Runtime, Product: s.Product, Role: s.Role, Model: s.Model, Effort: s.Effort}
	for _, e := range b.entries {
		if e == want {
			return
		}
	}
	j.fail("model check: revision %d has no entry %s/%s for runtime %s, model %s, effort %q", b.id, s.Product, s.Role, s.Runtime, s.Model, s.Effort)
}

// judgeModel is the model check, a pure function of the attempt's evidence, its settled model, its
// step's role and the revision its task binds.
func judgeModel(j *judgment, recs []storage.LedgerRecord, model, role string, b boundRevision) {
	var found []storage.LedgerRecord
	for _, r := range recs {
		if r.Kind == evidence.KindModelSelection {
			found = append(found, r)
		}
	}
	switch {
	case len(found) == 0 && b.id == 0:
		return
	case len(found) == 0:
		j.fail("model check: the task binds revision %d and the attempt has no model-selection entry", b.id)
		return
	case len(found) > 1:
		j.problem("model check: the attempt has %d model-selection entries, not one", len(found))
		return
	}
	s, err := evidence.DecodeModelSelection(found[0].Payload)
	if err != nil {
		j.problem("model check: %v", err)
		return
	}
	judgeSelection(j, s, model, role, b)
}
