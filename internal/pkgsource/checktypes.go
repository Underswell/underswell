package pkgsource

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The check of a package source (dynamic sandbox slice 2): a probe fetches the source's index through the deps proxy
// with its credential and the answer says whether it was reached and whether the credential was accepted. The answer
// is built of closed classes and numbers only: no text of the source, of the proxy or of the runner reaches it, so
// no value can.

// Check is the answer of one check.
type Check struct {
	ID        string
	Name      string
	Revision  int64
	Reachable bool
	Auth      string // ok (a credential accepted), none (no credential needed), denied, or unknown
	Class     string // why an index was not reached: dns, refused, timeout, tls, proxy_denied or other; empty when reached
	Status    int    // the index's HTTP status; 0 when not reached
	At        time.Time
}

// Probe is what a runner is asked: the source as stored and its credential, the one place the value goes.
type Probe struct {
	Source     Stored
	Credential Credential
}

// Reply is what a runner saw: whether an HTTP answer came back, its status, and a class when none did.
type Reply struct {
	Reached bool
	Status  int
	Class   string
}

// Prober is the probe container behind the deps proxy. It renders the credential onto its own tmpfs and never logs it.
type Prober interface {
	Probe(ctx context.Context, p Probe) (Reply, error)
}

// Errors of a check. A message names no value.
var (
	// ErrCheckBusy: a check is running; one at a time, whatever the source.
	ErrCheckBusy = errors.New("a check is running already")
	// ErrCheckDisabled: the source is not enabled; the proxy's allowlist is made of enabled sources, so a disabled one
	// is refused before any file is read or any runner asked.
	ErrCheckDisabled = fmt.Errorf("%w: the source is disabled", ErrRefused)
	// ErrProbeFailed: the runner could not run the probe (not the same as a source that was not reached).
	ErrProbeFailed = errors.New("the probe could not run")
)
