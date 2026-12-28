package prep

import (
	"context"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// RecheckVolume is Recheck's volume half, for a holder of the entry and the attempt's image but not the snapshot's inputs: it
// is VerifyVolume for the project and installation the caller established.
func RecheckVolume(ctx context.Context, d sandbox.Docker, rec evidence.DependencyPreparation, project, instance, image string, l sandbox.Limits) error {
	return VerifyVolume(ctx, d, rec, project, instance, image, l)
}
