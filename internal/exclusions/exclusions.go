// Package exclusions is the one apply of a change to a project's package exclusions: the API's route and uw-auth
// on the host share it. A change reads the current revision, works out the new set of names and stores one new
// revision through storage.ExclusionWriter, naming the account; a change that leaves the set as it is stores
// nothing.
package exclusions

import (
	"context"
	"errors"
	"regexp"
	"time"

	"underswell/internal/storage"
)

var projectName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,39}$")

// ValidProject reports whether name is a project's name.
func ValidProject(name string) bool { return projectName.MatchString(name) }

// The refusals the Service gives before anything is stored.
var (
	ErrProject     = errors.New("the project name is not a project name")
	ErrActor       = errors.New("the change names no account, or a way other than session or host")
	ErrNotOwner    = storage.ErrNotOwner
	ErrReason      = errors.New("the reason is longer than 512 bytes")
	ErrNoName      = errors.New("no package was named")
	ErrNotExcluded = errors.New("the package is not excluded")
	ErrTooMany     = errors.New("a project excludes at most 64 packages")
)

// Actor is the account that makes a change and the way it came: a browser session or the host command. Owner says that the
// caller checked before it called that the account may make the change (a signed-in person, or the first account for the host command); a change without it is refused before anything is read.
type Actor struct {
	AccountID, Via string
	Owner          bool
}

// Reader is the current revision of a project (storage.SettledReader).
type Reader interface {
	CurrentExclusions(ctx context.Context, project string) (storage.StoredExclusions, error)
}

// Writer is the one write port (storage.ExclusionWriter).
type Writer interface {
	Store(ctx context.Context, r storage.ExclusionRevision) error
}

// Setting is a project's exclusions as stored: the revision's id (0 when none is stored), the names in PEP 503 form,
// the reason and server time of the revision, and whether this call stored a new revision.
type Setting struct {
	Project  string
	ID       int64
	Packages []string
	Reason   string
	StoredAt time.Time
	Changed  bool
	// By is the revision's account and Via its way, "session" or "host"; "" is none stored or not recorded.
	By, Via string
}

func setting(project string, cur storage.StoredExclusions, changed bool) Setting {
	names := cur.Packages
	if names == nil {
		names = []string{}
	}
	return Setting{Project: project, ID: cur.ID, Packages: names, Reason: cur.Reason, StoredAt: cur.StoredAt, Changed: changed, By: cur.AccountID, Via: cur.Via}
}
