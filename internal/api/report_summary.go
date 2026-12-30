package api

import (
	"cmp"
	"maps"
	"slices"
)

// GET /api/reports/summary, the counts of every metric in the period, with the outcomes, the decisions' routes per
// outcome and the failed verifications' checks (a verdict with two failed checks counts once in fail and once under
// each check).

// countBy counts evs by key.
func countBy(evs []reportEvent, key func(reportEvent) string, keys ...string) map[string]any {
	out := map[string]any{"total": len(evs)}
	for _, k := range keys {
		out[k] = 0
	}
	for _, e := range evs {
		if k := key(e); k != "" {
			out[k] = out[k].(int) + 1
		}
	}
	return out
}

func outcomeOf(e reportEvent) string { return e.Outcome }

func summaryJSON(evs map[string][]reportEvent) map[string]any {
	runs := countBy(evs[MetricRuns], outcomeOf, "succeeded", "failed", "errored")
	verification := countBy(evs[MetricVerification], outcomeOf, "pass", "fail", "error")
	checks, unknown := map[string]int{}, 0
	for _, e := range evs[MetricVerification] {
		if e.Outcome == "fail" && len(e.Checks) == 0 {
			unknown++
		}
		for _, c := range e.Checks {
			checks[c]++
		}
	}
	list := []map[string]any{}
	byCount := func(a, b string) int { return cmp.Or(cmp.Compare(checks[b], checks[a]), cmp.Compare(a, b)) }
	for _, c := range slices.SortedFunc(maps.Keys(checks), byCount) {
		list = append(list, map[string]any{"check": c, "count": checks[c]})
	}
	verification["failed_checks"], verification["fail_without_checks"] = list, unknown
	decisions := countBy(evs[MetricDecisions], outcomeOf, "approve", "reject")
	routes := map[string]any{}
	for _, action := range []string{"approve", "reject"} {
		r := countBy(nil, outcomeOf, "direct", "delegated", "not-recorded")
		for _, e := range evs[MetricDecisions] {
			if e.Outcome == action {
				n, _ := r[e.Route].(int) // "policy" is counted only where there is one
				r[e.Route] = n + 1
			}
		}
		delete(r, "total")
		routes[action] = r
	}
	decisions["routes"] = routes
	return map[string]any{"tasks_created": len(evs[MetricTasks]), "runs_settled": runs, "verification": verification,
		"decisions": decisions, "land": countBy(evs[MetricLand], outcomeOf, "landed", "refused")}
}
