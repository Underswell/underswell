package api

import (
	"errors"
	"net/http"
	"time"

	"underswell/internal/auth"
)

// The report handlers; none writes.

// reportStart reads the period, or answers and returns false.
func (h *readsHandler) reportStart(w http.ResponseWriter, r *http.Request) (reportPeriod, bool) {
	p, bad := periodQuery(r, time.Now())
	switch {
	case bad != "":
		refuse(w, http.StatusBadRequest, bad)
	case h.reps == nil:
		unavailable(w)
	default:
		return p, true
	}
	return p, false
}

// reportFailed answers 422 for too many records, else the fixed internal error.
func (h *readsHandler) reportFailed(w http.ResponseWriter, err error) {
	if errors.Is(err, errTooManyRecords) {
		refuse(w, http.StatusUnprocessableEntity, "the period holds too many records: choose a shorter one")
		return
	}
	h.internal(w, "read a report", err)
}

func (h *readsHandler) reportSummary(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	p, ok := h.reportStart(w, r)
	if !ok {
		return
	}
	evs := map[string][]reportEvent{}
	for _, m := range reportMetrics {
		e, err := h.events(r.Context(), m, p)
		if err != nil {
			h.reportFailed(w, err)
			return
		}
		evs[m] = e
	}
	writeJSON(w, http.StatusOK, p.json(summaryJSON(evs)))
}

func (h *readsHandler) reportRecords(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	metric, limit, keep, bad := recordQuery(r)
	if bad != "" {
		refuse(w, http.StatusBadRequest, bad)
		return
	}
	p, ok := h.reportStart(w, r)
	if !ok {
		return
	}
	evs, err := h.events(r.Context(), metric, p)
	if err != nil {
		h.reportFailed(w, err)
		return
	}
	var match []reportEvent
	for _, e := range evs {
		if keep(e) {
			match = append(match, e)
		}
	}
	page, next, ok := recordPageOf(match, r.URL.Query().Get("cursor"), limit)
	if !ok {
		refuse(w, http.StatusBadRequest, "cursor must be a next_cursor of this list")
		return
	}
	rows := []map[string]any{}
	for _, e := range page {
		var checks, seconds any
		if metric == MetricVerification {
			checks = append([]string{}, e.Checks...)
		}
		if metric == MetricRuns && e.Seconds >= 0 {
			seconds = e.Seconds
		}
		row := map[string]any{"id": e.ID, "task_id": orNull(e.TaskID), "at": stamp(e.At), "outcome": e.Outcome,
			"route": orNull(e.Route), "account_id": orNull(e.Account), "requested_as": orNull(e.As), "phase": orNull(e.Phase), "checks": checks, "seconds": seconds}
		if e.AlreadyThere {
			row["already_there"] = true
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, p.json(map[string]any{"metric": metric, "total": len(match), "records": rows, "next_cursor": orNull(next)}))
}

func (h *readsHandler) reportPhases(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	p, ok := h.reportStart(w, r)
	if !ok {
		return
	}
	runs, err := h.events(r.Context(), MetricRuns, p)
	if err != nil {
		h.reportFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p.json(phasesJSON(runs)))
}
