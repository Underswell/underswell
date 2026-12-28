package server

import (
	"errors"
	"fmt"

	"underswell/internal/api"
	"underswell/internal/engine"
)

// landBusy names the API's ErrLandBusy for a create that Land's own exclusion refused (lanes delivery B); the engine's
// error stays wrapped, so it is still a busy engine (storage.ErrAttemptOpen) to any other reader.
func landBusy(err error) error {
	if errors.Is(err, engine.ErrLandBusy) {
		return fmt.Errorf("server: %w: %w", api.ErrLandBusy, err)
	}
	return err
}
