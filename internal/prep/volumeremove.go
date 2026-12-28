package prep

import (
	"context"
	"errors"
	"strings"
	"time"

	"underswell/internal/sandbox"
)

// removeBound is the bound of the removal of a volume a failed run created, independent of the caller's context.
const removeBound = time.Minute

// removeCreated removes the cache volume this run created and could not complete: it is named with the run's own 128 random
// bits, so no other volume can have that name. It is the only removal of a cache volume in the engine; the removal has its
// own bound, and its failure is an error naming the volume.
func removeCreated(ctx context.Context, d sandbox.Docker, vol string) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeBound)
	defer cancel()
	if res, err := d.Run(rctx, nil, "volume", "rm", vol); err != nil && !absentAnswer(res, vol) {
		return errors.New("prep: the cache volume " + vol + " was not removed: " + strings.TrimSpace(res.Stderr))
	}
	return nil
}
