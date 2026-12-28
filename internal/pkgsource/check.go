package pkgsource

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Holder runs read while it holds the lock of the source id (Service.Held), so that no writer is between the commit
// of its revision and the publication of its file while read looks at both.
type Holder interface {
	Held(ctx context.Context, id string, read func() error) error
}

// Checker checks one source at a time, whatever the source: the application builds ONE Checker and shares it (a
// guard in internal/server pins that). The record and the credential file are read as one pair under the source's
// lock (Hold), so a rotation in progress is waited for and a change that did not end is refused; the credential goes
// to the runner, the only place it goes, and is wiped when the check ends. The answer is built of the runner's closed
// classes and numbers (Check): the runner's error text is dropped, never kept.
type Checker struct {
	Store   SourceLister
	Creds   CredentialReader
	Hold    Holder
	Prober  Prober
	Timeout time.Duration    // the probe's bound; 0 is a minute
	Now     func() time.Time // nil is time.Now
	mu      sync.Mutex
}

// lockWait bounds the wait for a writer of the source's credential (a variable, so that the wait can be shortened).
var lockWait = 15 * time.Second

// Check probes the live, enabled source id. A disabled source is refused: the proxy allows enabled sources only.
func (c *Checker) Check(ctx context.Context, id string) (Check, error) {
	if err := checkID(id); err != nil {
		return Check{}, err
	}
	if !c.mu.TryLock() {
		return Check{}, ErrCheckBusy
	}
	defer c.mu.Unlock()
	src, cred, err := c.pair(ctx, id)
	if err != nil {
		return Check{}, err
	}
	defer cred.Wipe()
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rep, err := c.Prober.Probe(pctx, Probe{Source: src, Credential: cred})
	switch {
	case err != nil && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
		rep = Reply{Class: "timeout"}
	case err != nil:
		return Check{}, ErrProbeFailed
	}
	out := Check{ID: id, Name: src.Name, Revision: src.Revision, At: c.now().UTC()}
	out.Reachable, out.Auth, out.Class, out.Status = classify(rep, src.Credential != "none" && src.Credential != "")
	return out, nil
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}
