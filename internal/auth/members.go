package auth

import (
	"context"
	"errors"

	"underswell/internal/authstate"
)

// People is who can enter and who was invited and has not come, for a person in her browser.
func (s *Service) People(ctx context.Context, p Principal) ([]authstate.Member, []authstate.Invitation, error) {
	if p.Via != ViaSession {
		return nil, nil, ErrNeedsSession
	}
	return s.store.Membership(ctx)
}

// OthersConfirmed are the confirmed addresses of everybody but the signed-in person, to be told of what she changed.
func (s *Service) OthersConfirmed(ctx context.Context, p Principal) ([]string, error) {
	members, err := s.store.Members(ctx)
	if err != nil {
		return nil, err
	}
	var to []string
	for _, m := range members {
		if m.ID != p.AccountID && m.Confirmed && m.Email != "" {
			to = append(to, m.Email)
		}
	}
	return to, nil
}

// Profile is the signed-in person herself.
func (s *Service) Profile(ctx context.Context, p Principal) (authstate.OwnProfile, error) {
	if p.Via != ViaSession {
		return authstate.OwnProfile{}, ErrNeedsSession
	}
	own, err := s.store.OwnProfile(ctx, p.AccountID)
	if errors.Is(err, authstate.ErrNoAccount) {
		return authstate.OwnProfile{}, ErrUnauthenticated
	}
	return own, err
}
