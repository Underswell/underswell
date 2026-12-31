package exclusions

import (
	"context"
	"errors"
	"slices"

	"underswell/internal/storage"
)

// Service applies the changes on a Reader and a Writer.
type Service struct {
	Reads  Reader
	Writes Writer
}

// Current is the project's exclusions as stored; none stored is ID 0 and no names.
func (s Service) Current(ctx context.Context, project string) (Setting, error) {
	if !projectName.MatchString(project) {
		return Setting{}, ErrProject
	}
	cur, err := s.Reads.CurrentExclusions(ctx, project)
	if err != nil {
		return Setting{}, err
	}
	return setting(project, cur, false), nil
}

// change checks the ask, works out the new names from the current ones and stores a revision when they differ.
func (s Service) change(ctx context.Context, project, reason, def string, by Actor, next func(revision int64, have []string) ([]string, error)) (Setting, error) {
	switch {
	case by.AccountID == "" || by.Via != "session" && by.Via != "host":
		return Setting{}, ErrActor
	case !by.Owner:
		return Setting{}, ErrNotOwner
	case len(reason) > 512:
		return Setting{}, ErrReason
	case reason == "":
		reason = def
	}
	cur, err := s.Current(ctx, project)
	if err != nil {
		return Setting{}, err
	}
	want, err := next(cur.ID, cur.Packages)
	switch {
	case err != nil:
		return Setting{}, err
	case slices.Equal(want, cur.Packages):
		return cur, nil
	case len(want) > 64:
		return Setting{}, ErrTooMany
	}
	rev := storage.ExclusionRevision{Project: project, PrevID: cur.ID, Packages: want, AccountID: by.AccountID, Via: by.Via, Reason: reason}
	if err := s.Writes.Store(ctx, rev); err != nil {
		return Setting{}, err
	}
	got, err := s.Current(ctx, project)
	if err != nil {
		return Setting{}, errors.Join(errors.New("the revision was stored but could not be read back"), err)
	}
	got.Changed = true
	return got, nil
}
