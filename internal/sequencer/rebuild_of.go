package sequencer

import (
	"context"

	"underswell/internal/engine"
	"underswell/internal/storage"
)

// current is the plan's current try: the last try of the first entry that has not landed; none when that entry has
// no try yet or every entry landed.
func current(states []EntryState) (string, Try, bool) {
	for _, entry := range states {
		if len(entry.Tries) == 0 {
			return "", Try{}, false
		}
		if last := entry.Tries[len(entry.Tries)-1]; last.Landing != "landed" {
			return entry.Label, last, true
		}
	}
	return "", Try{}, false
}

// rebuildOf is the rebuild the try needs, if any: once more after an errored first rebuild of the same source; else
// one of a passing candidate, not rejected, not landed, whose base is not the newest landed commit. None while the
// project's switch is off.
func (s *Sequencer) rebuildOf(ctx context.Context, tr Try, landed []storage.LandedTask) (engine.RebuildRequest, bool, error) {
	var r engine.RebuildRequest
	switch {
	case tr.rebuild.TaskID != "" && tr.Attempt == "errored" && tr.rebuild.Try == 1:
		r = engine.RebuildRequest{SourceTaskID: tr.rebuild.SourceTaskID, Try: 2}
	case tr.Attempt != "succeeded" || tr.Verdict != "pass" || tr.Decision == "reject" || tr.Landing != "":
		return r, false, nil
	default:
		head, err := s.cfg.Reads.LandingResult(ctx, landed[len(landed)-1].DecisionID)
		if err != nil {
			return r, false, err
		}
		base, err := s.rb.reads.TaskBase(ctx, tr.TaskID)
		if err != nil || base == head.FinalCommit {
			return r, false, err
		}
		r = engine.RebuildRequest{SourceTaskID: tr.TaskID, Try: 1}
	}
	flips, err := s.rb.reads.SwitchFlips(ctx, s.cfg.Project.Project, 1)
	if err != nil || len(flips) == 0 || flips[0].State != "on" {
		return r, false, err
	}
	return r, true, nil
}
