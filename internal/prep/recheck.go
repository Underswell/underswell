package prep

import (
	"context"
	"errors"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// Recheck is the check before a re-run on a prepared cache when the snapshot's inputs are held: the key recomputed from
// them must be the entry's, and then the exact recorded volume is checked by VerifyVolume (a generation of the project,
// the key, project and installation labels, the content digest). The project and the installation are given by the
// caller, never read from the volume.
func Recheck(ctx context.Context, d sandbox.Docker, rec evidence.DependencyPreparation, project, instance string, in KeyInput, l sandbox.Limits) error {
	key, err := Key(in)
	if err != nil {
		return err
	}
	if key != rec.Key {
		return errors.New("prep: the snapshot's key " + key + " is not the entry's " + rec.Key)
	}
	if err := MountsAgree(rec, in); err != nil {
		return err
	}
	return VerifyVolume(ctx, d, rec, project, instance, in.ComposedID, l)
}
