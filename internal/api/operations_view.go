package api

import (
	"context"
	"net/http"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// headOf is where the head plan p of a lane stands: the first entry whose try has not landed. An untried entry
// whose prerequisites landed gets its wait code later, from every lane (operations).
func (h *readsHandler) headOf(ctx context.Context, p storage.StoredPlan, entries []PlanEntry, plans []storage.StoredPlan) (laneView, error) {
	lv := laneView{Lane: entries[0].Lane, PlanID: p.ID, PlanPath: p.Path}
	tries, err := h.ops.ConsoleEntryTasks(ctx, p.ID)
	if err != nil {
		return lv, err
	}
	for _, e := range entries {
		lv.Entry = e.Label
		t, ok := latestTry(tries, e.Label)
		if !ok {
			lv.State = LaneWaiting
			for _, ref := range e.After {
				landed, task, err := h.prerequisite(ctx, plans, ref)
				if err != nil || !landed {
					lv.Code, lv.Prerequisite, lv.PrerequisiteTask = WaitAfter, ref, task
					return lv, err
				}
			}
			return lv, nil
		}
		task, v, err := h.triedTask(ctx, t)
		if err != nil {
			return lv, err
		}
		if state, code, landed := triedWork(v); !landed {
			lv.State, lv.Code, lv.TaskID, lv.Try = state, code, task, t.Try
			return lv, nil
		}
	}
	lv.Entry, lv.State, lv.Code = "", LaneWaiting, WaitPlanDone
	return lv, nil
}

// maxStopped bounds the stopped plans an answer lists: the newest, by registration.
const maxStopped = 10

// operations reads the lanes of this project's open plans, in the order of their oldest open plan, the plans that do
// not decode, the newest stopped plans with their reasons, the Planner switch and the attempts open on each slot.
func (h *readsHandler) operations(ctx context.Context) (map[string]any, error) {
	plans, err := h.ops.ConsolePlans(ctx)
	if err != nil {
		return nil, err
	}
	lanes, at, unreadable := []laneView{}, map[string]int{}, []map[string]any{}
	stopped := []map[string]any{}
	for _, p := range plans {
		if p.Project != h.project.Name {
			continue
		}
		if p.Ended {
			if p.Outcome == "stopped" {
				stopped = append(stopped, map[string]any{"plan_id": p.ID, "plan_path": p.Path, "outcome": p.Outcome, "reason": publicReason(p.Reason)})
			}
			continue
		}
		entries, ok, err := h.entriesOf(ctx, p)
		switch {
		case err != nil:
			return nil, err
		case !ok:
			unreadable = append(unreadable, map[string]any{"plan_id": p.ID, "plan_path": p.Path, "state": LaneUnknown})
			continue
		}
		if i, seen := at[entries[0].Lane]; seen {
			lanes[i].Queued = append(lanes[i].Queued, p.ID)
			continue
		}
		lv, err := h.headOf(ctx, p, entries, plans)
		if err != nil {
			return nil, err
		}
		at[lv.Lane] = len(lanes)
		lanes = append(lanes, lv)
	}
	flips, err := h.ops.SwitchFlips(ctx, h.project.Name, 1)
	if err != nil {
		return nil, err
	}
	sw := "off"
	if len(flips) > 0 {
		sw = flips[0].State
	}
	open, err := h.open.OpenAttempts(ctx)
	if err != nil {
		return nil, err
	}
	out := operationsJSON(lanes, unreadable, sw, h.inst.slots(), open)
	out["stopped_plans"] = stopped[max(len(stopped)-maxStopped, 0):]
	return out, nil
}

func (h *readsHandler) lanes(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if h.ops == nil || h.open == nil {
		unavailable(w)
		return
	}
	out, err := h.operations(r.Context())
	if err != nil {
		h.internal(w, "read the operations lanes", err)
		return
	}
	out["read_at"] = stamp(time.Now())
	writeJSON(w, http.StatusOK, out)
}
