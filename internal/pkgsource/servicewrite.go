package pkgsource

import (
	"context"
	"errors"
)

// SetCredential records the kind of c and puts its value in place, under the source's lock (see put).
func (s Service) SetCredential(ctx context.Context, id string, revision int64, c Credential, by Actor) (Stored, error) {
	if err := errors.Join(checkActor(by), c.Check()); err != nil {
		return Stored{}, invalid{err}
	}
	return s.locked(ctx, id, func() (Stored, error) {
		if c.Kind == "none" {
			return s.clear(ctx, id, revision, by)
		}
		return s.put(ctx, id, revision, c, by)
	})
}

// Remove records the removal of the source, then removes its file, under the source's lock.
func (s Service) Remove(ctx context.Context, id string, revision int64, by Actor) (Stored, error) {
	if err := checkActor(by); err != nil {
		return Stored{}, err
	}
	return s.locked(ctx, id, func() (Stored, error) { return s.drop(ctx, id, revision, by) })
}

// live is nil when a live source has the id at revision.
func (s Service) live(ctx context.Context, id string, revision int64) error {
	all, err := s.Store.PackageSources(ctx)
	if err != nil {
		return err
	}
	for _, st := range all {
		if st.ID == id && st.Revision == revision {
			return nil
		}
		if st.ID == id {
			return ErrMoved
		}
	}
	return ErrNoSource
}
