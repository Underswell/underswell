package engine

import (
	"context"
	"fmt"
	"time"

	"underswell/internal/evidence"
	"underswell/internal/prep"
)

// checkBound is the bound of one check of a recorded volume, so that a silent daemon cannot hold a slot for ever.
var checkBound = 2 * time.Minute

// logf writes one engine log line when the installation gave the Dynamic a log.
func (d *Dynamic) logf(format string, a ...any) {
	if d.Log != nil {
		fmt.Fprintln(d.Log, "engine: "+fmt.Sprintf(format, a...))
	}
}

// verifyVolume is the check of a recorded preparation, made before every use: prep.VerifyVolume of the exact recorded volume
// for the run's project and this installation, read by the task's own image.
func (d *Dynamic) verifyVolume(ctx context.Context, rec evidence.DependencyPreparation, run prep.Run) error {
	return prep.VerifyVolume(ctx, d.Docker, rec, run.Project, d.Instance, run.Image, d.Limits)
}
