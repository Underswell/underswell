package sequencer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/storage"
)

// afterState is whether every entry that an entry comes after has landed (lanes A): wait while one has not and a
// plan of its path is open; a stop reason when one never will. No after, no wait.
func (s *Sequencer) afterState(ctx context.Context, plans []storage.StoredPlan, after []string) (wait bool, stop string, err error) {
	for _, ref := range after {
		planID, label, _ := strings.Cut(ref, "/")
		landed, open, known := false, false, false
		for _, p := range plans {
			if p.Path != "plans/"+planID+"/" || s.elsewhere(p) { // another project's plan of this path is not it
				continue
			}
			known, open = true, open || !p.Ended
			tasks, err := s.cfg.Store.EntryTasks(ctx, p.ID)
			if err != nil {
				return false, "", err
			}
			for _, task := range tasks {
				if task.Entry != label {
					continue
				}
				followed, err := s.follow(ctx, Try{TaskID: task.TaskID}) // lanes B: a landed rebuild is the entry's landing
				if err != nil {
					return false, "", err
				}
				d, err := s.cfg.Reads.TaskDecision(ctx, followed.TaskID)
				if errors.Is(err, storage.ErrNoDecision) {
					continue
				} else if err != nil {
					return false, "", err
				}
				l, err := s.cfg.Reads.LandingResult(ctx, d.ID)
				if errors.Is(err, storage.ErrNoLandingResult) {
					continue
				} else if err != nil {
					return false, "", err
				}
				landed = landed || l.Outcome == "landed"
			}
		}
		switch {
		case landed:
		case !known:
			return false, fmt.Sprintf("after %s: plan %s is not registered", ref, planID), nil
		case !open:
			return false, fmt.Sprintf("after %s: the entry did not land and its plan ended", ref), nil
		default:
			wait = true
		}
	}
	return wait, "", nil
}
