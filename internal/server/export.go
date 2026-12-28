package server

import (
	"context"
	"errors"
	"fmt"
	"io"

	"underswell/internal/api"
	"underswell/internal/engine"
)

// ExportEngine is the engine's export of a landed decision.
type ExportEngine interface {
	Export(ctx context.Context, decisionID string, start func(ref, commit string) io.Writer) error
}

// exports is the API's export port over the engine. It asks the engine once, passes start through
// and maps the engine's refusals to the API's; storage.ErrNoDecision passes as it is.
type exports struct{ engine ExportEngine }

func (x exports) Export(ctx context.Context, decisionID string, start func(ref, commit string) io.Writer) error {
	err := x.engine.Export(ctx, decisionID, start)
	for _, m := range []struct{ engine, api error }{
		{engine.ErrNotApproved, api.ErrNotApproved},
		{engine.ErrLandingNotConfigured, api.ErrLandingNotConfigured},
		{engine.ErrNotLanded, api.ErrNotLanded},
		{engine.ErrExportTargetMoved, api.ErrExportTargetMoved},
		{engine.ErrExportHeaderMismatch, api.ErrExportHeaderMismatch},
	} {
		if errors.Is(err, m.engine) {
			return fmt.Errorf("%w (%w)", m.api, err)
		}
	}
	return err
}
