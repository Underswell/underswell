package engine

import (
	"context"
	"errors"

	"underswell/internal/evidence"
	"underswell/internal/prep"
)

// PreparedFinder is the read behind Reuse: the newest recorded preparation of a key and a cache volume
// (storage.SettledReader.PreparedByKey).
type PreparedFinder interface {
	PreparedByKey(ctx context.Context, key, prefix string) (evidence.DependencyPreparation, bool, error)
}

// ReuseFrom is the engine's Reuse over a recorded-preparation read, asked for the project's own volume of the key. An
// entry that names another key or volume is an error, never a record: the engine would mount what it names.
func ReuseFrom(f PreparedFinder) Reuse { return reuseOf{f} }

type reuseOf struct{ f PreparedFinder }

func (r reuseOf) Prepared(ctx context.Context, project, key string) (evidence.DependencyPreparation, bool, error) {
	prefix, err := prep.VolumePrefix(project, key)
	if err != nil {
		return evidence.DependencyPreparation{}, false, err
	}
	rec, ok, err := r.f.PreparedByKey(ctx, key, prefix)
	if err != nil || !ok {
		return evidence.DependencyPreparation{}, false, err
	}
	if rec.Key != key || !prep.IsGeneration(project, key, rec.Volume) {
		return evidence.DependencyPreparation{}, false, errors.New("engine: the recorded preparation is not a generation of the project's cache volume for the key asked")
	}
	return rec, true, nil
}
