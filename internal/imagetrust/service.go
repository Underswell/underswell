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

// Seen is the setting the caller's page showed for the host: its id and revision, or the zero value for none.
type Seen struct {
	ID       string
	Revision int64
}

// SetSeen is Set for a page: it changes nothing unless the host's setting is still the one the page showed.
func (s Service) SetSeen(ctx context.Context, host, level, reason string, seen Seen, by Actor) (Setting, error) {
	return s.set(ctx, host, level, reason, &seen, by)
}

// RemoveSeen is Remove for a page: it changes nothing unless the host's setting is still the one the page showed.
func (s Service) RemoveSeen(ctx context.Context, host string, seen Seen, by Actor) (Setting, error) {
	return s.remove(ctx, host, &seen, by)
}

// List gives the live settings by host.
func (s Service) List(ctx context.Context) ([]Setting, error) { return s.Store.TrustSettings(ctx) }

// Set trusts host at level, or changes the level and reason of the host's live setting at the revision just read.
// A setting that already has this level and reason is answered as it is: nothing is stored.
func (s Service) Set(ctx context.Context, host, level, reason string, by Actor) (Setting, error) {
	return s.set(ctx, host, level, reason, nil, by)
}

// set is Set and SetSeen; a nil seen is the host command, which showed nothing to compare.
func (s Service) set(ctx context.Context, host, level, reason string, seen *Seen, by Actor) (Setting, error) {
	if err := errors.Join(checkActor(by), Check(host, level, reason)); err != nil {
		return Setting{}, err
	}
	live, err := s.find(ctx, host)
	switch {
	case seen != nil && (err == nil && *seen != (Seen{live.ID, live.Revision}) || errors.Is(err, ErrNoSetting) && *seen != (Seen{})):
		return Setting{}, ErrMoved
	case errors.Is(err, ErrNoSetting):
		return s.Store.Trust(ctx, host, level, reason, by)
	case err != nil:
		return Setting{}, err
	case live.Level == level && live.Reason == reason:
		live.Unchanged = true
		return live, nil
	}
	return s.Store.ChangeTrust(ctx, live.ID, live.Revision, level, reason, by)
}

// Remove ends the live setting of host.
func (s Service) Remove(ctx context.Context, host string, by Actor) (Setting, error) {
	return s.remove(ctx, host, nil, by)
}

// remove is Remove and RemoveSeen. A host with no setting is ErrNoSetting whatever was shown: what was asked is so.
func (s Service) remove(ctx context.Context, host string, seen *Seen, by Actor) (Setting, error) {
	if err := errors.Join(checkActor(by), CheckHost(host)); err != nil {
		return Setting{}, err
	}
	live, err := s.find(ctx, host)
	if err != nil {
		return Setting{}, err
	}
	if seen != nil && *seen != (Seen{live.ID, live.Revision}) {
		return Setting{}, ErrMoved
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
