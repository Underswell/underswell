package storage

import (
	"context"
	"fmt"
)

// The one INSERT of a sandbox settings revision.

// Store stores r, or gives ErrSandboxSettingsMoved or ErrSandboxSettingsRefused. The table's checks and trigger run again.
func (w *SandboxSettingsWriter) Store(ctx context.Context, r SandboxRevision) error {
	var prev *int64
	if r.PrevID != 0 {
		prev = &r.PrevID
	}
	var flag, account *string
	switch r.Source {
	case "flag":
		if r.AccountID != "" {
			return fmt.Errorf("%w: a flag revision has no account", ErrSandboxSettingsRefused)
		}
		flag = &r.FlagRaw
	case "console":
		if r.FlagRaw != "" {
			return fmt.Errorf("%w: a console revision has no raw flag", ErrSandboxSettingsRefused)
		}
		account = &r.AccountID
	default:
		return fmt.Errorf("%w: the source is flag or console", ErrSandboxSettingsRefused)
	}
	_, err := w.pool.Exec(ctx,
		"INSERT INTO sandbox_settings_revisions (prev_id, scratch_bytes, source, flag_raw, account_id, reason) VALUES ($1, $2, $3, $4, $5::uuid, $6)",
		prev, r.ScratchBytes, r.Source, flag, account, r.Reason)
	return sandboxSettingsError(err)
}
