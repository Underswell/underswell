package server

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/api"
	"underswell/internal/engine"
	"underswell/internal/storage"
)

// LandEngine is the engine's explicit land request.
type LandEngine interface {
	LandAsked(ctx context.Context, decisionID, accountID string) (storage.LandingResult, bool, error)
}

// landings is the API's land port over the engine. It asks the engine once and maps the engine's
// reasons for settling nothing to the API's. Of the engine's result only whether it was stored before is passed
// on: the API reads the terminal result through the settled read port.
type landings struct{ engine LandEngine }

func (l landings) Land(ctx context.Context, decisionID, accountID string) (bool, error) {
	_, again, err := l.engine.LandAsked(ctx, decisionID, accountID)
	for _, m := range []struct{ engine, api error }{
		{engine.ErrNotApproved, api.ErrNotApproved},
		{engine.ErrLandingUnresolved, api.ErrLandingUnresolved},
		{engine.ErrLandingNotConfigured, api.ErrLandingNotConfigured},
		{engine.ErrLandingBackup, api.ErrLandingBackup},
		{engine.ErrLandBusy, api.ErrLandBusy}, // lanes B: Land's own exclusion
	} {
		if errors.Is(err, m.engine) {
			return false, fmt.Errorf("%w (%w)", m.api, err)
		}
	}
	return again, err
}
