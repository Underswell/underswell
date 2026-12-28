package api

import "underswell/internal/storage"

// operationsJSON is the answer of GET /api/operations/lanes. An untried entry whose prerequisites landed gets its wait
// code here: the entries in flight are the lanes' tried entries that run or wait, as the sequencer counts them.
func operationsJSON(lanes []laneView, unreadable []map[string]any, sw string, slots int, open []storage.Progress) map[string]any {
	inFlight := 0
	for _, l := range lanes {
		if l.TaskID != "" && l.State != LaneAttention {
			inFlight++
		}
	}
	list := []map[string]any{}
	for _, l := range lanes {
		if l.State == LaneWaiting && l.Code == "" {
			l.Code = untriedWait(sw, inFlight, slots)
		}
		var try any
		if l.Try != 0 {
			try = l.Try
		}
		list = append(list, map[string]any{"lane": l.Lane, "state": l.State, "wait": orNull(l.Code), "plan_id": l.PlanID,
			"plan_path": l.PlanPath, "entry": orNull(l.Entry), "task_id": orNull(l.TaskID), "try": try,
			"prerequisite": orNull(l.Prerequisite), "prerequisite_task_id": orNull(l.PrerequisiteTask),
			"queued_plans": append([]string{}, l.Queued...)})
	}
	running := []map[string]any{}
	for _, p := range open {
		running = append(running, map[string]any{"slot": p.Slot, "attempt_id": p.ID, "task_id": p.TaskID, "phase": p.Phase,
			"started_at": stamp(p.StartedAt)})
	}
	return map[string]any{"switch": sw, "slots": slots, "running": running, "lanes": list, "unreadable_plans": unreadable}
}
