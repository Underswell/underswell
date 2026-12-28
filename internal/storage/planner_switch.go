package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The Planner switch. Each flip is one append-only row, written through one port as uw_ledger and
// read back through the settled port.

var (
	// ErrSwitchMoved: the flip does not replace the project's latest flip, or the account is not the
	// owner's; nothing was stored.
	ErrSwitchMoved = errors.New("the switch moved: the flip does not replace its latest flip")
	// ErrSwitchRefused: the flip breaks a check of the table; nothing was stored.
	ErrSwitchRefused = errors.New("switch flip refused")
)

// SwitchFlip is one flip to store. PrevID is the flip it replaces, 0 for a project's first flip.
type SwitchFlip struct {
	PrevID                            int64
	Project, State, AccountID, Reason string
}

// StoredSwitchFlip is a flip as the settled side reads it back.
type StoredSwitchFlip struct {
	ID int64
	SwitchFlip
	FlippedAt time.Time
}

// SwitchWriter is the one port that writes flips (uw_ledger): one INSERT, so one implicit
// transaction with the trigger that binds it.
type SwitchWriter struct{ pool *pgxpool.Pool }

// NewSwitchWriterOf is the flip write port over the API's uw_ledger pool.
func NewSwitchWriterOf(d *DecisionDB) *SwitchWriter { return &SwitchWriter{pool: d.pool} }

// Flip stores f, or gives ErrSwitchMoved or ErrSwitchRefused.
func (w *SwitchWriter) Flip(ctx context.Context, f SwitchFlip) error {
	var prev *int64
	if f.PrevID != 0 {
		prev = &f.PrevID
	}
	_, err := w.pool.Exec(ctx,
		`INSERT INTO planner_switch_flips (prev_id, project, state, account_id, reason) VALUES ($1, $2, $3, $4, $5)`,
		prev, f.Project, f.State, f.AccountID, f.Reason)
	return flipError(err)
}

// flipError maps the insert's error. SW2b: flips are mapped and read fail closed. (checked)
func flipError(err error) error {
	if err == nil {
		return nil
	}
	switch sqlState, constraint := pgErrorCode(err); {
	case sqlState == "UW010" || (sqlState == "23505" && (constraint == "planner_switch_flips_one_successor" || constraint == "planner_switch_flips_one_first")):
		return fmt.Errorf("%w: %v", ErrSwitchMoved, pgMessage(err))
	case sqlState == "23514" || sqlState == "23503" || sqlState == "22P02":
		return fmt.Errorf("%w: %v", ErrSwitchRefused, pgMessage(err))
	}
	return fmt.Errorf("flip planner switch: %w", err)
}

// SwitchState is the state a read of flips gives.
func SwitchState(flips []StoredSwitchFlip, err error) string {
	if err == nil && len(flips) > 0 && flips[0].State == "on" {
		return "on"
	}
	return "off"
}
