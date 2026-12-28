package imagetrust

import (
	"context"
	"errors"
)

// Service is the one apply of a change to the trust settings, shared by the API and uw-auth on the host (design
// addendum 3.4). A setting is checked, then stored; the database writes the audit row itself. The settings are
// found by host, which is their key: a live host has one setting.
type Service struct{ Store Store }

// ErrNoSetting: no live setting has the host.
var ErrNoSetting = errors.New("no live setting has this host")

func checkActor(by Actor) error {
	if by.AccountID == "" || by.Via != "session" && by.Via != "host" {
		return errors.New("the change names no account, or a way other than session or host")
	}
	return nil
}

// List gives the live settings by host.
func (s Service) List(ctx context.Context) ([]Setting, error) { return s.Store.TrustSettings(ctx) }

// Set trusts host at level, or changes the level and reason of the host's live setting at the revision just read.
// A setting that already has this level and reason is answered as it is: nothing is stored.
func (s Service) Set(ctx context.Context, host, level, reason string, by Actor) (Setting, error) {
	if err := errors.Join(checkActor(by), Check(host, level, reason)); err != nil {
		return Setting{}, err
	}
	live, err := s.find(ctx, host)
	switch {
	case errors.Is(err, ErrNoSetting):
		return s.Store.Trust(ctx, host, level, reason, by)
	case err != nil:
		return Setting{}, err
	case live.Level == level && live.Reason == reason:
		return live, nil
	}
	return s.Store.ChangeTrust(ctx, live.ID, live.Revision, level, reason, by)
}

// Remove ends the live setting of host.
func (s Service) Remove(ctx context.Context, host string, by Actor) (Setting, error) {
	if err := errors.Join(checkActor(by), CheckHost(host)); err != nil {
		return Setting{}, err
	}
	live, err := s.find(ctx, host)
	if err != nil {
		return Setting{}, err
	}
	return s.Store.Untrust(ctx, live.ID, live.Revision, by)
}

// find is the live setting of host, or ErrNoSetting.
func (s Service) find(ctx context.Context, host string) (Setting, error) {
	all, err := s.Store.TrustSettings(ctx)
	if err != nil {
		return Setting{}, err
	}
	for _, st := range all {
		if st.Host == host {
			return st, nil
		}
	}
	return Setting{}, ErrNoSetting
}
