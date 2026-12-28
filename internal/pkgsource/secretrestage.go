package pkgsource

import (
	"errors"
	"fmt"
)

// ErrNotRenewable: a change that keeps the credential was refused before anything was stored; the cause names the source, no value.
var ErrNotRenewable = fmt.Errorf("%w: the credential of the source is not usable as it is: set it again before changing it", ErrRefused)

// Restage stages the file of the source id again for revision to, when it is whole for revision from: a change that
// keeps the credential advances the revision, so the file is renewed and published after the commit. A file that can
// never match a later revision (missing, older, no revision line) has nothing to renew: no staged file, no error. One a
// later revision could match (a newer one), one that cannot be read and a change that did not end are ErrNotRenewable:
// the change is refused and only a new credential or its removal recovers it.
func (d Dir) Restage(id string, from, to int64) (Staged, error) {
	if err := d.check(id); err != nil {
		return nil, err
	}
	if from < 1 || to != from+1 {
		return nil, errors.New("secrets: the revision to renew the file of " + id + " for is not the next one")
	}
	if err := d.Unfinished(id); err != nil {
		return nil, fmt.Errorf("%w (source %s: %v)", ErrNotRenewable, id, err)
	}
	c, err := ReadCredential(d, id)
	defer c.Wipe()
	switch {
	case errors.Is(err, ErrNoCredential), errors.Is(err, ErrRevisionHeader):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("%w (source %s: its file cannot be read)", ErrNotRenewable, id)
	case c.Revision > from:
		return nil, fmt.Errorf("%w (source %s: its file is for revision %d, ahead of %d)", ErrNotRenewable, id, c.Revision, from)
	case c.Revision != from:
		return nil, nil
	}
	c.Revision = to
	return d.stage(id, c)
}

// couldMatch conservatively protects an installed file that the next revision might admit.
func (d Dir) couldMatch(id string, revision int64) bool {
	c, err := ReadCredential(d, id)
	defer c.Wipe()
	if errors.Is(err, ErrNoCredential) || errors.Is(err, ErrRevisionHeader) {
		return false
	}
	return err != nil || c.Revision >= revision
}
