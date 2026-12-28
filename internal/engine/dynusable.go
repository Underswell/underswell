package engine

import (
	"context"
	"errors"

	"underswell/internal/evidence"
	"underswell/internal/prep"
)

// usable is the record of id that this process or the Reuse port holds, checked against its volume now; it is found only
// when its volume is a generation of the project's own for the key and passes the check. A volume that fails it is dropped
// from memory and left in place, and a new generation is prepared; a check that cannot tell is an error. Nothing is removed.
func (d *Dynamic) usable(ctx context.Context, id, key string, run prep.Run) (evidence.DependencyPreparation, bool, error) {
	rec, ok := d.cached(id)
	if !ok && d.Reuse != nil {
		var err error
		if rec, ok, err = d.Reuse.Prepared(ctx, run.Project, key); err != nil {
			return evidence.DependencyPreparation{}, false, err
		}
	}
	if !ok {
		return evidence.DependencyPreparation{}, false, nil
	}
	if rec.Key != key || !prep.IsGeneration(run.Project, key, rec.Volume) {
		d.forget(id)
		d.logf("the recorded preparation of key %.12s is not a generation of the project's cache volume; it is ignored and a new generation is prepared", key)
		return evidence.DependencyPreparation{}, false, nil
	}
	if err := prep.MountsAgree(rec, run.In); err != nil {
		d.forget(id)
		d.logf("the recorded preparation of key %.12s does not match the inputs in use (%v); a new generation is prepared", key, err)
		return evidence.DependencyPreparation{}, false, nil
	}
	check := d.recheck
	if check == nil {
		check = d.verifyVolume
	}
	cctx, cancel := context.WithTimeout(ctx, checkBound)
	defer cancel()
	switch err := check(cctx, rec, run); {
	case err == nil:
		d.remember(id, rec)
		return rec, true, nil
	case errors.As(err, new(*prep.StaleVolume)):
		d.forget(id)
		d.logf("the recorded preparation of key %.12s failed its check (%v); the volume is left as it is and a new generation is prepared", key, err)
		return evidence.DependencyPreparation{}, false, nil
	default:
		return evidence.DependencyPreparation{}, false, err
	}
}
