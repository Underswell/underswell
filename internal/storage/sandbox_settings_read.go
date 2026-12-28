package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The current sandbox settings as uw_reader reads them, for the GET route, the server's start rule and the engine's
// setting.

// StoredSandboxSettings is the current revision. ID 0 is none stored. LatestFlagRaw is the raw start flag of the latest revision whose
// source is "flag", nil when there is none. It is a Go value only, never marshalled.
type StoredSandboxSettings struct {
	ID            int64
	ScratchBytes  int64
	Source        string
	FlagRaw       *string
	AccountID     *string
	Reason        string
	CreatedAt     time.Time
	LatestFlagRaw *string
}

// CurrentSandboxSettings reads sandbox_settings_current (migration 023); none stored is ID 0 and no error.
func (r *SettledReader) CurrentSandboxSettings(ctx context.Context) (StoredSandboxSettings, error) {
	var s StoredSandboxSettings
	err := r.pool.QueryRow(ctx,
		"SELECT id, scratch_bytes, source, flag_raw, account_id::text, reason, created_at, latest_flag_raw FROM sandbox_settings_current").
		Scan(&s.ID, &s.ScratchBytes, &s.Source, &s.FlagRaw, &s.AccountID, &s.Reason, &s.CreatedAt, &s.LatestFlagRaw)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return StoredSandboxSettings{}, nil
	case err != nil:
		return StoredSandboxSettings{}, fmt.Errorf("read the current sandbox settings: %w", err)
	}
	return s, nil
}
