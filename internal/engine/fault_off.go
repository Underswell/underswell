//go:build !e2e

package engine

import (
	"context"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// The fault hook of the e2e build. The production build has none: these functions change nothing
// (internal/guards checks the binary's symbols).

func (e *Engine) faultEntry(_ *attempt, entry evidence.Entry) (evidence.Entry, error) {
	return entry, nil
}

func (e *Engine) faultAfterAgent(context.Context, *attempt) error { return nil }

func (e *Engine) faultSnapshot(context.Context, *attempt, sandbox.Snapshot) error { return nil }

func (e *Engine) faultDropReviewWrite(*attempt) bool { return false }
