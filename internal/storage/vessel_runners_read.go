package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Package VR: the runners and the execution list on uw_reader, through 019's views only. No token secret or
// digest is readable there; a token is its public id and its dates.

// VesselRunnerView is one runner registration with its latest report (Hello, the raw hello, nil before the
// first), its live tokens at the time asked and the unsettled execution it holds, or nil.
type VesselRunnerView struct {
	ID, Name, RegisteredBy                 string
	RegisteredAt                           time.Time
	RetiredAt, LastHelloAt, TokenExpiresAt *time.Time
	Hello                                  []byte
	LiveTokens                             int
	Current                                *VesselExecutionView
}

// VesselTokenView is one runner token's public facts.
type VesselTokenView struct {
	ID                   string
	CreatedAt, ExpiresAt time.Time
	RevokedAt            *time.Time
}

// VesselExecutionView is one execution of the list with its job's needs and, once settled, its result row
// without the sealed bytes.
type VesselExecutionView struct {
	ExecutionID, JobID, OriginKind, OriginTaskID, Product, CreatedBy, OS, Arch string
	RunnerID, RunnerName, RunnerPhase                                          string
	TimeoutSeconds                                                             int
	CreatedAt                                                                  time.Time
	AssignedAt, HeartbeatAt, CancelRequestedAt, SettledAt                      *time.Time
	Result                                                                     *VesselResultView
}

// VesselExecutionQuery selects the list: State open, settled or all; RunnerID empty for every runner.
type VesselExecutionQuery struct {
	State, RunnerID string
	Limit           int
}

const vesselRunnerRows = "SELECT o.runner_id::text, o.name, o.registered_by, o.registered_at, o.retired_at, o.last_hello_at, o.hello, " +
	"(SELECT count(*) FROM vessel_runner_token_facts t WHERE t.runner_id = o.runner_id AND t.revoked_at IS NULL AND t.expires_at > $1), " +
	"(SELECT max(t.expires_at) FROM vessel_runner_token_facts t WHERE t.runner_id = o.runner_id AND t.revoked_at IS NULL AND t.expires_at > $1) " +
	"FROM vessel_runner_overview o WHERE $2 = '' OR o.runner_id::text = $2 ORDER BY o.registered_at, o.runner_id"

const vesselExecutionRows = "SELECT x.execution_id::text, x.job_id::text, x.origin_kind, coalesce(x.origin_task_id::text, ''), x.product, x.created_by, " +
	"x.os, x.arch, coalesce(x.runner_id::text, ''), coalesce(x.runner_name, ''), x.runner_phase, x.timeout_seconds, x.created_at, " +
	"x.assigned_at, x.heartbeat_at, x.cancel_requested_at, x.settled_at, r.source, coalesce(r.runner_id::text, ''), r.outcome, r.reason, " +
	"r.ack_id::text, r.evidence_complete, r.artifact_count, r.stored_at " +
	"FROM vessel_execution_list x LEFT JOIN settled_vessel_results r ON r.execution_id = x.execution_id "

// ServerInstance is the instance id the runners pin.
func (r *VesselReader) ServerInstance(ctx context.Context) (string, error) {
	var id string
	if err := r.d.pool.QueryRow(ctx, "SELECT server_instance_id::text FROM vessel_instance_read").Scan(&id); err != nil {
		return "", fmt.Errorf("vessel instance: %w", err)
	}
	return id, nil
}

// Runners reads every registration, oldest first, with its tokens live at at.
func (r *VesselReader) Runners(ctx context.Context, at time.Time) ([]VesselRunnerView, error) {
	return r.runners(ctx, at, "")
}

// Runner reads one registration and all its tokens, oldest first; ok is false when there is none.
func (r *VesselReader) Runner(ctx context.Context, id string, at time.Time) (VesselRunnerView, []VesselTokenView, bool, error) {
	runners, err := r.runners(ctx, at, id)
	if err != nil || len(runners) == 0 {
		return VesselRunnerView{}, nil, false, err
	}
	rows, err := r.d.pool.Query(ctx, "SELECT token_id, created_at, expires_at, revoked_at FROM vessel_runner_token_facts WHERE runner_id::text = $1 ORDER BY created_at, token_id", id)
	if err != nil {
		return VesselRunnerView{}, nil, false, fmt.Errorf("vessel runner tokens: %w", err)
	}
	tokens, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VesselTokenView, error) {
		var t VesselTokenView
		return t, row.Scan(&t.ID, &t.CreatedAt, &t.ExpiresAt, &t.RevokedAt)
	})
	if err != nil {
		return VesselRunnerView{}, nil, false, fmt.Errorf("vessel runner tokens: %w", err)
	}
	return runners[0], tokens, true, nil
}

func (r *VesselReader) runners(ctx context.Context, at time.Time, id string) ([]VesselRunnerView, error) {
	rows, err := r.d.pool.Query(ctx, vesselRunnerRows, at, id)
	if err != nil {
		return nil, fmt.Errorf("vessel runners: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VesselRunnerView, error) {
		var v VesselRunnerView
		return v, row.Scan(&v.ID, &v.Name, &v.RegisteredBy, &v.RegisteredAt, &v.RetiredAt, &v.LastHelloAt, &v.Hello, &v.LiveTokens, &v.TokenExpiresAt)
	})
	if err != nil {
		return nil, fmt.Errorf("vessel runners: %w", err)
	}
	held, err := r.executions(ctx, vesselExecutionRows+"WHERE x.runner_id IS NOT NULL AND x.settled_at IS NULL AND ($1 = '' OR x.runner_id::text = $1)", id)
	if err != nil {
		return nil, err
	}
	for i := range out {
		for j := range held {
			if held[j].RunnerID == out[i].ID {
				out[i].Current = &held[j]
			}
		}
	}
	return out, nil
}

// Executions reads the list: open oldest first, then settled newest first, at most q.Limit rows.
func (r *VesselReader) Executions(ctx context.Context, q VesselExecutionQuery) ([]VesselExecutionView, error) {
	if q.State != "open" && q.State != "settled" && q.State != "all" {
		return nil, errors.New("vessel executions: state is open, settled or all")
	}
	return r.executions(ctx, vesselExecutionRows+"WHERE ($1 = 'all' OR ($1 = 'open') = (x.settled_at IS NULL)) AND ($2 = '' OR x.runner_id::text = $2) "+
		"ORDER BY x.settled_at IS NOT NULL, CASE WHEN x.settled_at IS NULL THEN x.created_at END, x.settled_at DESC, x.execution_id LIMIT $3", q.State, q.RunnerID, q.Limit)
}

func (r *VesselReader) executions(ctx context.Context, q string, args ...any) ([]VesselExecutionView, error) {
	rows, err := r.d.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("vessel executions: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (VesselExecutionView, error) {
		var v VesselExecutionView
		var source, outcome, reason, ack *string
		var resRunner string
		var complete *bool
		var count *int
		var stored *time.Time
		err := row.Scan(&v.ExecutionID, &v.JobID, &v.OriginKind, &v.OriginTaskID, &v.Product, &v.CreatedBy, &v.OS, &v.Arch, &v.RunnerID,
			&v.RunnerName, &v.RunnerPhase, &v.TimeoutSeconds, &v.CreatedAt, &v.AssignedAt, &v.HeartbeatAt, &v.CancelRequestedAt, &v.SettledAt,
			&source, &resRunner, &outcome, &reason, &ack, &complete, &count, &stored)
		if err == nil && source != nil {
			v.Result = &VesselResultView{Source: *source, RunnerID: resRunner, Outcome: *outcome, Reason: *reason, AckID: *ack,
				EvidenceComplete: *complete, ArtifactCount: *count, StoredAt: *stored}
		}
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("vessel executions: %w", err)
	}
	return out, nil
}
