package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// GET /api/reports/records, the records behind a count: one row per event, newest first (event time, then id),
// filtered by outcome, route (decisions), check (verification) or phase (runs and verification), in pages. total
// counts every matching row; the cursor is the last row's "<time>|<id>".

// Record page bounds.
const (
	recordPage    = 50
	recordPageMax = 100
)

// recordFilter keeps the events that match the query's filters, or says which filter does not apply.
func recordFilter(metric string, q map[string][]string) (func(reportEvent) bool, string) {
	get := func(k string) string { return strings.Join(q[k], "") }
	outcome, route, check, phase := get("outcome"), get("route"), get("check"), get("phase")
	switch {
	case route != "" && metric != MetricDecisions:
		return nil, "route applies to decisions only"
	case check != "" && metric != MetricVerification:
		return nil, "check applies to verification only"
	case phase != "" && metric != MetricRuns && metric != MetricVerification:
		return nil, "phase applies to runs and verification only"
	}
	return func(e reportEvent) bool {
		return (outcome == "" || e.Outcome == outcome) && (route == "" || e.Route == route) &&
			(check == "" || slices.Contains(e.Checks, check)) && (phase == "" || e.Phase == phase)
	}, ""
}

// recordPageOf is the page of evs (ordered) after cursor, at most limit rows, and the next cursor ("" for none).
func recordPageOf(evs []reportEvent, cursor string, limit int) ([]reportEvent, string, bool) {
	start := 0
	if cursor != "" {
		at, id, ok := strings.Cut(cursor, "|")
		t, err := time.Parse(time.RFC3339Nano, at)
		if !ok || err != nil || id == "" {
			return nil, "", false
		}
		for start < len(evs) && (evs[start].At.After(t) || evs[start].At.Equal(t) && evs[start].ID >= id) {
			start++
		}
	}
	page := evs[start:min(start+limit, len(evs))]
	if start+limit >= len(evs) {
		return page, "", true
	}
	last := page[len(page)-1]
	return page, stamp(last.At) + "|" + last.ID, true
}

// recordQuery reads the metric, the limit and the filters.
func recordQuery(r *http.Request) (string, int, func(reportEvent) bool, string) {
	q := r.URL.Query()
	metric := q.Get("metric")
	if !slices.Contains(reportMetrics, metric) {
		return "", 0, nil, "metric must be one of tasks, runs, verification, decisions, land"
	}
	limit := recordPage
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > recordPageMax {
			return "", 0, nil, "limit must be 1 to 100"
		}
		limit = n
	}
	keep, bad := recordFilter(metric, q)
	return metric, limit, keep, bad
}
