package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/storage"
)

// laneView is one lane: its head (the oldest open plan of the lane), where the head stands, and the lane's later
// open plans. Empty strings and a zero try are JSON null.
type laneView struct {
	Lane, State, Code, PlanID, PlanPath, Entry, TaskID, Prerequisite, PrerequisiteTask string
	Try                                                                                int
	Queued                                                                             []string
}

// maxFollow bounds a try's chain of rebuilds, as the sequencer's.
const maxFollow = 64

// follow is a try's task as its newest rebuild, as the sequencer follows it (lanes B).
func (h *readsHandler) follow(ctx context.Context, taskID string) (string, error) {
	for range maxFollow {
		rb, err := h.ops.RebuildsFrom(ctx, taskID)
		if err != nil || len(rb) == 0 {
			return taskID, err
		}
		taskID = rb[len(rb)-1].TaskID
	}
	return taskID, fmt.Errorf("task %s has a chain of more than %d rebuilds", taskID, maxFollow)
}

// entriesOf decodes plan p's entries from its approved review artifact with the sequencer's decoder; false when it
// does not decode (or the server gave no decoder).
func (h *readsHandler) entriesOf(ctx context.Context, p storage.StoredPlan) ([]PlanEntry, bool, error) {
	if h.inst.PlanEntries == nil {
		return nil, false, nil
	}
	d, err := h.settled.Decision(ctx, p.DecisionID)
	if err != nil {
		return nil, false, err
	}
	art, err := h.settled.ReviewArtifact(ctx, d.AttemptID)
	if errors.Is(err, storage.ErrNoReviewArtifact) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	name := strings.TrimSuffix(strings.TrimPrefix(p.Path, "plans/"), "/")
	entries, err := h.inst.PlanEntries(art, p.ReviewDigest, name)
	return entries, err == nil && len(entries) > 0, nil
}

// triedTask is a try's task, followed to its newest rebuild, and its projection.
func (h *readsHandler) triedTask(ctx context.Context, t storage.PlanEntryTask) (string, CandidateView, error) {
	task, err := h.follow(ctx, t.TaskID)
	if err != nil {
		return "", CandidateView{}, err
	}
	v, err := h.candidateView(ctx, task)
	return task, v, err
}

// prerequisite is whether ref ("<plan>/<label>") landed in a plan of this project of that path, and its newest followed try's task.
func (h *readsHandler) prerequisite(ctx context.Context, plans []storage.StoredPlan, ref string) (bool, string, error) {
	name, label, _ := strings.Cut(ref, "/")
	last := ""
	for _, p := range plans {
		if p.Project != h.project.Name || p.Path != "plans/"+name+"/" {
			continue
		}
		tries, err := h.ops.ConsoleEntryTasks(ctx, p.ID)
		if err != nil {
			return false, "", err
		}
		for _, t := range tries {
			if t.Entry != label {
				continue
			}
			task, v, err := h.triedTask(ctx, t)
			if err != nil {
				return false, "", err
			}
			if _, _, landed := triedWork(v); landed {
				return true, task, nil
			}
			last = task
		}
	}
	return false, last, nil
}
