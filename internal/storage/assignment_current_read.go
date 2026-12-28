package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"underswell/internal/models"
)

// The current model assignment as uw_reader reads it, for the GET route, the console, the start
// check and the drain check.

// StoredAssignment is the current revision: its id, digest, reason, server time and entries. ID 0 is
// none stored. It is a Go value only, never marshalled.
type StoredAssignment struct {
	ID       int64
	Digest   string
	Reason   string
	StoredAt time.Time
	Entries  []models.Entry
}

// CurrentAssignment reads model_assignment_current (migration 012); none stored is ID 0 and no error.
func (r *SettledReader) CurrentAssignment(ctx context.Context) (StoredAssignment, error) {
	var a StoredAssignment
	var entries string
	err := r.pool.QueryRow(ctx, "SELECT id, digest, reason, stored_at, entries::text FROM model_assignment_current").
		Scan(&a.ID, &a.Digest, &a.Reason, &a.StoredAt, &entries)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return StoredAssignment{}, nil
	case err != nil:
		return StoredAssignment{}, fmt.Errorf("read the current model assignment: %w", err)
	}
	if a.Entries, err = decodeEntries(entries); err != nil {
		return StoredAssignment{}, fmt.Errorf("revision %d: %w", a.ID, err)
	}
	return a, nil
}
