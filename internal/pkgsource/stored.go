package pkgsource

import (
	"context"
	"errors"
	"time"
)

// Stored is a source as the database holds it: the definition, the kind of its credential and who set it when
// (never the value; design 5.2), its revision and its creation.
type Stored struct {
	ID string
	Source
	Credential      string    // none, basic or token
	CredentialSetAt time.Time // zero when none
	CredentialSetBy string    // the account; empty when none
	Revision        int64
	CreatedAt       time.Time
	// Who made the last change of the definition and by which way ("session" or "host"), and the way the credential
	// was set ("" is none, or not read), both read from the audit rows, those of before migration 035 too.
	ChangedBy, ChangedVia, CredentialSetVia string
}

// Actor is who changes a source: a person through her browser session, or the first account on the host (uw-auth).
type Actor struct{ AccountID, Via string }

// Errors of the store. A message names no value.
var (
	// ErrMoved: the source is not at the expected revision, or it is removed; nothing changed.
	ErrMoved = errors.New("the source moved: read it again")
	// ErrName: a live source has the name already; nothing changed.
	ErrName = errors.New("a source has this name already")
	// ErrRefused: the database refused the change (a removed or unknown account, a check, nothing changed).
	ErrRefused = errors.New("the change was refused")
	// ErrInvalid: the definition or the credential was found not valid before anything was written.
	ErrInvalid = errors.New("the definition or the credential is not valid")
)

// Store is the one store of the sources (storage.AuthStore on uw_auth). Every write gives the source as stored
// after it; the database writes the audit row of each change itself (migration 020).
type Store interface {
	AddSource(ctx context.Context, s Source, by Actor) (Stored, error)
	SetSource(ctx context.Context, id string, revision int64, s Source, by Actor) (Stored, error)
	SetSourceCredential(ctx context.Context, id string, revision int64, kind string, by Actor) (Stored, error)
	RemoveSource(ctx context.Context, id string, revision int64, by Actor) (Stored, error)
	PackageSources(ctx context.Context) ([]Stored, error)
}

// invalid is ErrInvalid with the words of the check that found it.
type invalid struct{ error }

func (e invalid) Unwrap() error      { return e.error }
func (invalid) Is(target error) bool { return target == ErrInvalid }
