package pkgsource

import (
	"context"
	"errors"
)

// Secrets is the one writer of the credential files (Dir): a writer takes the source's lock, a credential is staged
// first and published after its revision is committed.
type Secrets interface {
	Lock(ctx context.Context, id string) (unlock func(), err error)
	Stage(id string, c Credential) (Staged, error)
	// Restage renews the file of id for revision to when it is whole for revision from; no staged file and no error when it can never match a later one; ErrNotRenewable when a later revision could match it or its state is unknown.
	Restage(id string, from, to int64) (Staged, error)
	Remove(id string) error
}

// Service is the one apply of a change to the sources, shared by the API and uw-auth on the host (design 5.3). A
// definition is checked, then stored. A credential change holds the source's file lock, so one writer at a time
// acts across the CLI and the API, and goes in this order: the id is checked, the lock taken, the revision
// checked, the value staged in a file beside its place, the revision committed, and only then the file put in
// place and the directory synced; a refused or failed commit leaves the file in place as it was. A removal is
// recorded first and the file removed after. No error holds a value.
type Service struct {
	Store   Store
	Secrets Secrets
}

// ErrNoSource: no live source has the id.
var ErrNoSource = errors.New("no live source has this id")

func checkActor(by Actor) error {
	if by.AccountID == "" || by.Via != "session" && by.Via != "host" {
		return errors.New("the change names no account, or a way other than session or host")
	}
	return nil
}

// List gives the live sources by name.
func (s Service) List(ctx context.Context) ([]Stored, error) { return s.Store.PackageSources(ctx) }

// Add checks and stores a new source.
func (s Service) Add(ctx context.Context, src Source, by Actor) (Stored, error) {
	if err := errors.Join(checkActor(by), src.Check()); err != nil {
		return Stored{}, invalid{err}
	}
	return s.Store.AddSource(ctx, src, by)
}

// Set checks and stores the definition of the source id at revision, under the source's lock (serviceset.go). A
// definition that moves the destination clears the credential in the same database change.
func (s Service) Set(ctx context.Context, id string, revision int64, src Source, by Actor) (Stored, error) {
	if err := errors.Join(checkActor(by), checkID(id), src.Check()); err != nil {
		return Stored{}, invalid{err}
	}
	return s.locked(ctx, id, func() (Stored, error) { return s.set(ctx, id, revision, src, by) })
}
