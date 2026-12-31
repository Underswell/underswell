package storage

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The sandbox settings' revisions, written as uw_ledger through one port, in the form of the model assignment's
// (assignment_store.go). A 'console' revision carries the account of the person; a 'flag' revision carries the raw
// start flag, even when it is empty, and no account.

var (
	// ErrSandboxSettingsMoved: the revision does not replace the latest revision, or the account is not a live one; nothing was stored.
	ErrSandboxSettingsMoved = errors.New("the sandbox settings moved: the revision does not replace their latest revision")
	// ErrSandboxSettingsRefused: the revision breaks a check of the table; nothing was stored.
	ErrSandboxSettingsRefused = errors.New("sandbox settings revision refused")
)

// SandboxRevision is one revision to store. PrevID is the revision it replaces, 0 for the first. Source is "flag" or "console".
type SandboxRevision struct {
	PrevID       int64
	ScratchBytes int64
	Source       string
	FlagRaw      string // the raw start flag, for Source "flag" only
	AccountID    string // the person's account, for Source "console" only
	Reason       string
}

// SandboxSettingsWriter is the one port that writes the revisions (uw_ledger): one INSERT, so one implicit transaction with the trigger that
// binds it. It reads nothing back: uw_ledger has INSERT only.
type SandboxSettingsWriter struct{ pool *pgxpool.Pool }

// NewSandboxSettingsWriterOf is the revision write port over the API's uw_ledger pool.
func NewSandboxSettingsWriterOf(d *DecisionDB) *SandboxSettingsWriter {
	return &SandboxSettingsWriter{pool: d.pool}
}

// sandboxSettingsError maps the insert's error: the two raise texts of the bind trigger (UW011) and the two unique violations mean moved,
// any other check means refused.
func sandboxSettingsError(err error) error {
	if err == nil {
		return nil
	}
	switch sqlState, constraint := pgErrorCode(err); {
	case sqlState == "UW011" && (pgMessage(err) == notOwnerText || pgMessage(err) == notLatestText),
		sqlState == "23505" && (constraint == "sandbox_settings_revisions_one_successor" || constraint == "sandbox_settings_revisions_one_first"):
		return fmt.Errorf("%w: %v", ErrSandboxSettingsMoved, pgMessage(err))
	case sqlState == "UW011" || sqlState == "23514" || sqlState == "23503" || sqlState == "22P02":
		return fmt.Errorf("%w: %v", ErrSandboxSettingsRefused, pgMessage(err))
	}
	return fmt.Errorf("store sandbox settings: %w", err)
}
