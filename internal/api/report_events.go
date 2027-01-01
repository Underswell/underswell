package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"underswell/internal/storage"
)

// The counted records of each report metric. One event is one record: a task by its creation, a run (settled
// attempt) by its settlement, a verdict by its judgment, a decision by its time and a Land result by its
// settlement.

// Report metrics.
const (
	MetricTasks        = "tasks"
	MetricRuns         = "runs"
	MetricVerification = "verification"
	MetricDecisions    = "decisions"
	MetricLand         = "land"
)

var reportMetrics = []string{MetricTasks, MetricRuns, MetricVerification, MetricDecisions, MetricLand}

// errTooManyRecords: the period holds more than reportMaxRecords records of a metric.
var errTooManyRecords = errors.New("too many records")

// reportEvent is one counted record. Phase is the verdict's step ("" when unknown); Seconds a run's time, or -1 when its
// interval is unusable; Ordinal a run's place in its task's workflow.
type reportEvent struct {
	ID, TaskID, Outcome, Route, Account, Phase string
	As                                         string // a landing's requested_as
	At                                         time.Time
	Checks                                     []string
	Seconds                                    float64
	Ordinal                                    int
	AlreadyThere                               bool // a landing found made: nobody who asked made it
}

// failedChecks are the gates a verdict's gates record ({gate, passed, reason} each) did not pass; nil when unreadable.
func failedChecks(gates []byte) []string {
	var list []map[string]any
	if json.Unmarshal(gates, &list) != nil {
		return nil
	}
	var out []string
	for _, g := range list {
		name, _ := g["gate"].(string)
		if passed, _ := g["passed"].(bool); !passed && name != "" {
			out = append(out, name)
		}
	}
	return out
}

// routeOf is a decision's authorization route for the reports: direct (the owner's console or token), delegated (an
// OK reference), policy or not-recorded (before 018), from the route words of authorityJSON.
func routeOf(d storage.StoredDecision) string {
	switch authorityJSON(d)["route"] {
	case "owner-console", "owner-token":
		return "direct"
	case "delegated-ok":
		return "delegated"
	case "policy":
		return "policy"
	}
	return "not-recorded"
}

// events reads metric's records of this project in p, newest first (event time, then id).
func (h *readsHandler) events(ctx context.Context, metric string, p reportPeriod) ([]reportEvent, error) {
	read := map[string]func(context.Context, string, time.Time, time.Time) ([]reportEvent, error){
		MetricTasks: h.taskEvents, MetricRuns: h.runEvents, MetricVerification: h.verdictEvents,
		MetricDecisions: h.decisionEvents, MetricLand: h.landEvents}[metric]
	out, err := read(ctx, h.project.Name, p.From, p.end())
	if err != nil {
		return nil, err
	}
	if len(out) > reportMaxRecords {
		return nil, errTooManyRecords
	}
	slices.SortFunc(out, func(a, b reportEvent) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.ID, a.ID))
	})
	return out, nil
}
