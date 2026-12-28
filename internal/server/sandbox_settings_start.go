package server

import (
	"context"
	"fmt"

	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// The server's start rule for the sandbox settings, raw flag against raw flag. An absent flag is no opinion; a present
// one that is new wins once per change.

type settingsReads interface {
	CurrentSandboxSettings(ctx context.Context) (storage.StoredSandboxSettings, error)
}

type settingsWrites interface {
	Store(ctx context.Context, r storage.SandboxRevision) error
}

// applyScratchFlag inserts at most one 'flag' revision and returns the settings in force:
//   - no flag, no revision yet: one revision with the empty raw flag and the default, so the console has a current revision to replace;
//   - no flag, any revision: nothing, whatever the console set;
//   - a flag equal to the latest 'flag' revision's raw value: nothing, a console revision made since then stays in force;
//   - any other flag: one revision with the raw value and its bytes, which becomes the current value.
func applyScratchFlag(ctx context.Context, reads settingsReads, writes settingsWrites, o Options) (storage.StoredSandboxSettings, error) {
	cur, err := reads.CurrentSandboxSettings(ctx)
	if err != nil {
		return storage.StoredSandboxSettings{}, fmt.Errorf("sandbox settings could not be read: %w", err)
	}
	switch {
	case o.ScratchRaw == "" && cur.ID != 0:
		return cur, nil
	case o.ScratchRaw != "" && cur.LatestFlagRaw != nil && *cur.LatestFlagRaw == o.ScratchRaw:
		return cur, nil
	}
	reason, bytes := "the start flag --sandbox-scratch-size changed", o.ScratchBytes
	if o.ScratchRaw == "" {
		reason, bytes = "the first start: the default", sandbox.DefaultScratchBytes
	}
	rev := storage.SandboxRevision{PrevID: cur.ID, ScratchBytes: bytes, Source: "flag", FlagRaw: o.ScratchRaw, Reason: reason}
	if err := writes.Store(ctx, rev); err != nil {
		return storage.StoredSandboxSettings{}, fmt.Errorf("sandbox settings could not be stored: %w", err)
	}
	if cur, err = reads.CurrentSandboxSettings(ctx); err != nil {
		return storage.StoredSandboxSettings{}, fmt.Errorf("sandbox settings could not be read: %w", err)
	}
	return cur, nil
}
