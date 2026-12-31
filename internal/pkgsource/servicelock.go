package pkgsource

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// locked runs change while holding the file lock of the source id, so that one writer at a time acts on a source and
// the order of revisions equals the order of files, across the CLI and the API. The id is checked first: before the
// lock and before any change.
func (s Service) locked(ctx context.Context, id string, change func() (Stored, error)) (Stored, error) {
	if err := checkID(id); err != nil {
		return Stored{}, err
	}
	unlock, err := s.Secrets.Lock(ctx, id)
	if err != nil {
		return Stored{}, err
	}
	defer unlock()
	return change()
}

// Held runs read while holding the file lock of the source id, taken as a writer takes it. What read sees of the
// record and of the file is then one pair: no writer is between its commit and its publication (the check's
// reader). The id is checked first; a wait for the lock ends with ctx.
func (s Service) Held(ctx context.Context, id string, read func() error) error {
	_, err := s.locked(ctx, id, func() (Stored, error) { return Stored{}, read() })
	return err
}

// put checks the revision, stages the value in a file beside its place, commits the revision, and only then puts the
// file in place. A refused or failed commit discards the staged file and leaves the file in place as it was.
func (s Service) put(ctx context.Context, id string, revision int64, c Credential, by Actor) (Stored, error) {
	if err := s.live(ctx, id, revision); err != nil {
		return Stored{}, err
	}
	c.Revision = revision + 1 // the commit makes the next revision; the file carries it, and the check reads the file only under it
	staged, err := s.Secrets.Stage(id, c)
	if err != nil {
		return Stored{}, err
	}
	got, err := s.Store.SetSourceCredential(ctx, id, revision, c.Kind, by)
	if err != nil {
		return Stored{}, discarded(id, err, staged)
	}
	return got, behind(id, got, staged.Publish())
}

// discarded gives err and, when the staged file could not be removed, that too (the file in place is untouched).
func discarded(id string, err error, staged Staged) error {
	if derr := staged.Discard(); derr != nil {
		return errors.Join(err, fmt.Errorf("%w: source %s: %v", ErrStaleStage, id, derr))
	}
	return err
}

// renew stores the definition of a source that has a credential. The file is renewed for the revision the commit makes
// (Restage), the definition is committed, and only then is the file put in place. A refused or failed commit discards
// the staged file. A definition that moved the destination was committed with the credential cleared (the database
// does that in the same statement): the staged file is discarded and the file is removed, after the commit.
func (s Service) renew(ctx context.Context, id string, revision int64, src Source, by Actor) (Stored, error) {
	staged, err := s.Secrets.Restage(id, revision, revision+1)
	if err != nil {
		return Stored{}, err
	}
	got, err := s.Store.SetSource(ctx, id, revision, src, by)
	switch {
	case err != nil && staged != nil:
		return Stored{}, discarded(id, err, staged)
	case err != nil:
		return Stored{}, err
	case got.Credential == "none":
		if staged != nil {
			err = staged.Discard()
		}
		return got, behind(id, got, errors.Join(err, s.Secrets.Remove(id)))
	case staged == nil:
		return got, nil
	}
	return got, behind(id, got, staged.Publish())
}

// clear records that the source has no credential, then removes its file.
func (s Service) clear(ctx context.Context, id string, revision int64, by Actor) (Stored, error) {
	got, err := s.Store.SetSourceCredential(ctx, id, revision, "none", by)
	if err != nil {
		return Stored{}, err
	}
	return got, behind(id, got, s.Secrets.Remove(id))
}

// drop records the removal of the source, then removes its file.
func (s Service) drop(ctx context.Context, id string, revision int64, by Actor) (Stored, error) {
	got, err := s.Store.RemoveSource(ctx, id, revision, by)
	// The store says "moved" also for a source that is not there: a removal then says both.
	if errors.Is(err, ErrMoved) && errors.Is(s.liveWithin(ctx, id, revision), ErrNoSource) {
		err = fmt.Errorf("%w: %w", err, ErrNoSource)
	}
	if err != nil {
		return Stored{}, err
	}
	return got, behind(id, got, s.Secrets.Remove(id))
}

// lookLimit is the time of the read after a refused removal: the source's lock is held, so it is short; a variable, so that it can be made smaller.
var lookLimit = 5 * time.Second

// liveWithin is live with a time of its own; what it cannot read is not said to be gone.
func (s Service) liveWithin(ctx context.Context, id string, revision int64) error {
	ctx, cancel := context.WithTimeout(ctx, lookLimit)
	defer cancel()
	return s.live(ctx, id, revision)
}
