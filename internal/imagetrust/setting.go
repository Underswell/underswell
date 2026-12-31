// Package imagetrust holds the image trust settings of the dynamic sandbox: per registry host, off by default, set by a
// live person in her browser session or by the first account on the host (design addendum 3.4).
package imagetrust

import (
	"context"
	"errors"
	"time"
)

// The levels. UntrustedPublisher allows a reference on the host outside the publisher policy; InsecureTransport also
// allows plain HTTP or a certificate that does not verify (it implies the first).
const (
	UntrustedPublisher = "untrusted-publisher"
	InsecureTransport  = "insecure-transport"
)

// Setting is the trust of one host as stored: the level, a reason, who set it when, the revision. Nothing else.
type Setting struct {
	ID, Host, Level, Reason string
	Revision                int64
	SetBy                   string // the account of the last change
	SetVia                  string // its way: "session" or "host"
	SetAt, CreatedAt        time.Time
	Unchanged               bool // set by Service.Set: it was so before, nothing was written
}

// Actor is who changes a setting: a person through her browser session, or the first account on the host.
type Actor struct{ AccountID, Via string }

// Errors of the store.
var (
	// ErrMoved: the setting is not at the expected revision, or it is removed; nothing changed.
	ErrMoved = errors.New("the setting moved: read it again")
	// ErrHost: the host has a setting already; nothing changed.
	ErrHost = errors.New("the host has a setting already")
	// ErrRefused: the database refused the change (a removed or unknown account, a check, nothing changed).
	ErrRefused = errors.New("the change was refused")
)

// Store is the one store of the settings (storage.AuthStore on uw_auth). The database writes the audit row of each
// change itself (migration 021): the old and the new level, never the reason.
type Store interface {
	Trust(ctx context.Context, host, level, reason string, by Actor) (Setting, error)
	ChangeTrust(ctx context.Context, id string, revision int64, level, reason string, by Actor) (Setting, error)
	Untrust(ctx context.Context, id string, revision int64, by Actor) (Setting, error)
	TrustSettings(ctx context.Context) ([]Setting, error)
}
