package api

import (
	"cmp"
	"slices"
)

// GET /api/reports/phases, the median run time of each phase over the runs settled in the period, failures and
// retries included. A run without a known phase (no verdict step) or without a usable interval is left out and
// counted. Phases come in workflow order (their lowest ordinal), then by name.

// median is the middle of the sorted values, or the mean of the two middle ones.
func median(v []float64) float64 {
	s := slices.Sorted(slices.Values(v))
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func phasesJSON(runs []reportEvent) map[string]any {
	times, first := map[string][]float64{}, map[string]int{}
	noPhase, noInterval := 0, 0
	for _, e := range runs {
		switch {
		case e.Phase == "":
			noPhase++
		case e.Seconds < 0:
			noInterval++
		default:
			times[e.Phase] = append(times[e.Phase], e.Seconds)
			if o, seen := first[e.Phase]; !seen || e.Ordinal < o {
				first[e.Phase] = e.Ordinal
			}
		}
	}
	names := []string{}
	for p := range times {
		names = append(names, p)
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(first[a], first[b]), cmp.Compare(a, b)) })
	list := []map[string]any{}
	for _, p := range names {
		list = append(list, map[string]any{"phase": p, "median_seconds": median(times[p]), "included": len(times[p])})
	}
	return map[string]any{"phases": list, "excluded": map[string]any{"no_phase": noPhase, "no_interval": noInterval}}
}
