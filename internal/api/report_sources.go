package api

import (
	"context"
	"time"
)

// Each metric's events from its storage read.

func (h *readsHandler) taskEvents(ctx context.Context, project string, from, to time.Time) ([]reportEvent, error) {
	ts, err := h.reps.ReportTasks(ctx, project, from, to)
	out := []reportEvent{}
	for _, t := range ts {
		out = append(out, reportEvent{ID: t.ID, TaskID: t.ID, Outcome: "created", Account: t.CreatedBy, At: t.CreatedAt})
	}
	return out, err
}

// runEvents are the settled attempts, each with its verdict's step as its phase.
func (h *readsHandler) runEvents(ctx context.Context, project string, from, to time.Time) ([]reportEvent, error) {
	as, err := h.reps.ReportAttempts(ctx, project, from, to)
	if err != nil {
		return nil, err
	}
	vs, err := h.reps.ReportVerdicts(ctx, project, from, to, true)
	step := map[string]string{}
	for _, v := range vs {
		step[v.AttemptID] = v.Step
	}
	out := []reportEvent{}
	for _, a := range as {
		s := a.EndedAt.Sub(a.StartedAt).Seconds()
		if a.StartedAt.IsZero() || !a.EndedAt.After(a.StartedAt) {
			s = -1
		}
		out = append(out, reportEvent{ID: a.ID, TaskID: a.TaskID, Outcome: a.Status, Phase: step[a.ID], At: a.SettledAt,
			Seconds: s, Ordinal: a.Ordinal})
	}
	return out, err
}

func (h *readsHandler) verdictEvents(ctx context.Context, project string, from, to time.Time) ([]reportEvent, error) {
	vs, err := h.reps.ReportVerdicts(ctx, project, from, to, false)
	out := []reportEvent{}
	for _, v := range vs {
		out = append(out, reportEvent{ID: v.AttemptID, Outcome: v.Outcome, Phase: v.Step, At: v.JudgedAt, Checks: failedChecks(v.Gates)})
	}
	return out, err
}

func (h *readsHandler) decisionEvents(ctx context.Context, project string, from, to time.Time) ([]reportEvent, error) {
	ds, err := h.reps.ReportDecisions(ctx, project, from, to)
	out := []reportEvent{}
	for _, d := range ds {
		out = append(out, reportEvent{ID: d.ID, TaskID: d.TaskID, Outcome: d.Action, Route: routeOf(d), Account: d.AccountID, At: d.DecidedAt})
	}
	return out, err
}

// landEvents are the terminal Land results; one already on the branch is landed (its outcome says so), is told as
// already there and names nobody: whoever asked did not land it.
func (h *readsHandler) landEvents(ctx context.Context, project string, from, to time.Time) ([]reportEvent, error) {
	ls, err := h.reps.ReportLandings(ctx, project, from, to)
	out := []reportEvent{}
	for _, l := range ls {
		e := reportEvent{ID: l.DecisionID, Outcome: l.Outcome, Account: l.RequestedBy, As: l.RequestedAs, At: l.SettledAt}
		if l.AlreadyThere {
			e.Account, e.As, e.AlreadyThere = "", "", true
		}
		out = append(out, e)
	}
	return out, err
}
