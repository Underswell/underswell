package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SettledAttempt is the settled record of a finished attempt.
type SettledAttempt struct {
	ID, TaskID                         string
	Ordinal                            int
	Model, Status, Reason, FinalCommit string
	Usage                              []byte
	StartedAt, EndedAt, SettledAt      time.Time
	LedgerCount, LastSequence          int
	Cause                              string // empty is not known; Attempt fills it
}

// LedgerRecord is one stored ledger entry.
type LedgerRecord struct {
	Sequence, Revision int
	Subject, Kind      string
	Digest             string
	Payload            []byte
	RecordedAt         time.Time
}

// SettledReader is the one typed read port for settled attempts. Judging
// components (verifier, gates, analyzers) read attempts only through it. It
// cannot see a live attempt: the database gives its role no access to the live
// table, and a running attempt is simply not found here.
type SettledReader struct{ pool *pgxpool.Pool }

func NewSettledReader(pool *pgxpool.Pool) *SettledReader { return &SettledReader{pool: pool} }

// Attempt returns ErrNotSettled for an attempt that is not finished.
func (r *SettledReader) Attempt(ctx context.Context, attemptID string) (SettledAttempt, error) {
	var a SettledAttempt
	var usage string
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, task_id::text, ordinal, model, status, reason, COALESCE(final_commit, ''), usage::text,
		        started_at, ended_at, settled_at, ledger_count, last_sequence, cause
		   FROM settled_attempts WHERE id = $1`, attemptID).
		Scan(&a.ID, &a.TaskID, &a.Ordinal, &a.Model, &a.Status, &a.Reason, &a.FinalCommit, &usage,
			&a.StartedAt, &a.EndedAt, &a.SettledAt, &a.LedgerCount, &a.LastSequence, &a.Cause)
	if errors.Is(err, pgx.ErrNoRows) {
		return SettledAttempt{}, ErrNotSettled
	}
	if err != nil {
		return SettledAttempt{}, fmt.Errorf("read settled attempt: %w", err)
	}
	a.Usage = []byte(usage)
	return a, nil
}

// FinalAttempt returns the task's settled attempt with the highest ordinal, or ErrNotSettled when
// the task has none (the candidate of a one-step workflow).
func (r *SettledReader) FinalAttempt(ctx context.Context, taskID string) (SettledAttempt, error) {
	var id string
	err := r.pool.QueryRow(ctx,
		`SELECT id::text FROM settled_attempts WHERE task_id::text = $1 ORDER BY ordinal DESC LIMIT 1`, taskID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SettledAttempt{}, ErrNotSettled
	}
	if err != nil {
		return SettledAttempt{}, fmt.Errorf("read final attempt: %w", err)
	}
	return r.Attempt(ctx, id)
}

// Ledger returns the evidence of a settled attempt in order, or ErrNotSettled.
func (r *SettledReader) Ledger(ctx context.Context, attemptID string) ([]LedgerRecord, error) {
	if _, err := r.Attempt(ctx, attemptID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx,
		`SELECT sequence, revision, subject, kind, digest, payload::text, recorded_at
		   FROM settled_ledger WHERE attempt_id = $1 ORDER BY sequence`, attemptID)
	if err != nil {
		return nil, fmt.Errorf("read ledger: %w", err)
	}
	defer rows.Close()
	var out []LedgerRecord
	for rows.Next() {
		var rec LedgerRecord
		var payload string
		if err := rows.Scan(&rec.Sequence, &rec.Revision, &rec.Subject, &rec.Kind, &rec.Digest, &payload, &rec.RecordedAt); err != nil {
			return nil, fmt.Errorf("scan ledger: %w", err)
		}
		rec.Payload = []byte(payload)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Progress is all the console may know about a running attempt: it carries no
// result field. Slot is the execution slot it runs on (017; console v2 S3c).
type Progress struct {
	ID, TaskID string
	Phase      string
	StartedAt  time.Time
	Finished   bool
	Slot       int
}

// ProgressReader feeds the "running" indicator. Judging components must not use
// it (a guard test enforces that once judging packages exist).
type ProgressReader struct{ pool *pgxpool.Pool }

func NewProgressReader(pool *pgxpool.Pool) *ProgressReader { return &ProgressReader{pool: pool} }

func (r *ProgressReader) Progress(ctx context.Context, attemptID string) (Progress, error) {
	var p Progress
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, task_id::text, phase, started_at, finished, slot FROM attempt_progress WHERE id = $1`, attemptID).
		Scan(&p.ID, &p.TaskID, &p.Phase, &p.StartedAt, &p.Finished, &p.Slot)
	if errors.Is(err, pgx.ErrNoRows) {
		return Progress{}, ErrUnknown
	}
	if err != nil {
		return Progress{}, fmt.Errorf("read progress: %w", err)
	}
	return p, nil
}

// TaskOpen reports whether the task has an attempt that is not finished: its workflow is still
// running, so it has no candidate to review.
func (r *ProgressReader) TaskOpen(ctx context.Context, taskID string) (bool, error) {
	var open bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM attempt_progress WHERE task_id::text = $1 AND NOT finished)`, taskID).Scan(&open)
	if err != nil {
		return false, fmt.Errorf("read open attempts: %w", err)
	}
	return open, nil
}

// RunningAttempt is a running attempt and the execution slot it runs on (017).
type RunningAttempt = Progress

// OpenAttempt reads the task's attempt that is not finished, with its slot, or ErrUnknown when it has
// none. A task has at most one open attempt (001's per-task index).
func (r *ProgressReader) OpenAttempt(ctx context.Context, taskID string) (Progress, error) {
	var p Progress
	err := r.pool.QueryRow(ctx, `SELECT id::text, task_id::text, phase, started_at, finished, slot FROM attempt_progress
		WHERE task_id::text = $1 AND NOT finished`, taskID).Scan(&p.ID, &p.TaskID, &p.Phase, &p.StartedAt, &p.Finished, &p.Slot)
	if errors.Is(err, pgx.ErrNoRows) {
		return Progress{}, ErrUnknown
	}
	if err != nil {
		return Progress{}, fmt.Errorf("read the open attempt: %w", err)
	}
	return p, nil
}

// Running lists the attempts not finished, by slot: at most one per slot (017), so at most MaxSlots.
func (r *ProgressReader) Running(ctx context.Context) ([]RunningAttempt, error) {
	rows, err := r.pool.Query(ctx, "SELECT id::text, task_id::text, phase, started_at, finished, slot"+
		" FROM attempt_progress WHERE NOT finished ORDER BY slot")
	if err != nil {
		return nil, fmt.Errorf("read running attempts: %w", err)
	}
	defer rows.Close()
	var out []RunningAttempt
	for rows.Next() {
		var a RunningAttempt
		if err := rows.Scan(&a.ID, &a.TaskID, &a.Phase, &a.StartedAt, &a.Finished, &a.Slot); err != nil {
			return nil, fmt.Errorf("read running attempts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
