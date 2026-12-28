package pkgsource

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// pair reads the live source and, when the store records a credential, its file, as one pair under the source's lock.
// A writer in the middle of a change is waited for (at most lockWait, then ErrCheckBusy); a pair whose file is not the
// one the record names (a missing file, a file with no revision line, a file written for another revision or of another
// kind) is refused as ErrFileBehind. The credential comes back with the source or not at all.
func (c *Checker) pair(ctx context.Context, id string) (src Stored, cred Credential, err error) {
	if c.Hold == nil {
		return Stored{}, Credential{}, errors.New("pkgsource: the checker has no source lock")
	}
	wctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	err = c.Hold.Held(wctx, id, func() error {
		var rerr error
		src, cred, rerr = c.load(wctx, id)
		return rerr
	})
	switch {
	case err != nil && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
		return Stored{}, Credential{}, ErrCheckBusy
	case err != nil:
		return Stored{}, Credential{}, err
	}
	return src, cred, nil
}

func (c *Checker) load(ctx context.Context, id string) (Stored, Credential, error) {
	all, err := c.Store.PackageSources(ctx)
	if err != nil {
		return Stored{}, Credential{}, err
	}
	i := slices.IndexFunc(all, func(s Stored) bool { return s.ID == id })
	switch {
	case i < 0:
		return Stored{}, Credential{}, ErrNoSource
	case !all[i].Enabled:
		return Stored{}, Credential{}, ErrCheckDisabled
	case all[i].Credential == "none" || all[i].Credential == "":
		return all[i], Credential{Kind: "none"}, nil
	}
	cred, err := c.Creds.Read(id)
	switch {
	case errors.Is(err, ErrNoCredential):
		return Stored{}, Credential{}, fmt.Errorf("%w: source %s records a credential and has no file", ErrFileBehind, id)
	case errors.Is(err, ErrRevisionHeader):
		return Stored{}, Credential{}, fmt.Errorf("%w: source %s: its credential file carries no valid revision line (set the credential again)", ErrFileBehind, id)
	case err != nil:
		return Stored{}, Credential{}, err
	case cred.Revision != all[i].Revision:
		cred.Wipe()
		return Stored{}, Credential{}, fmt.Errorf("%w: source %s is at revision %d and its credential file was written for another", ErrFileBehind, id, all[i].Revision)
	case cred.Kind != all[i].Credential:
		cred.Wipe()
		return Stored{}, Credential{}, fmt.Errorf("%w: source %s records a %s credential and its file holds another kind", ErrFileBehind, id, all[i].Credential)
	}
	return all[i], cred, nil
}
