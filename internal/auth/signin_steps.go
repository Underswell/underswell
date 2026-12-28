package auth

import (
	"context"
	"errors"

	"underswell/internal/authstate"
)

// passed is a sign-in whose limit and password were checked: the account and the attempt charged.
type passed struct {
	account authstate.Account
	slot    authstate.SignInSlot
}

// firstFactor takes an attempt from the limit of the username and the source, then checks the
// password. An unknown username is checked against the decoy hash, so it costs what a wrong password
// costs, and every refusal is ErrUnauthenticated.
func (s *Service) firstFactor(ctx context.Context, username string, password []byte, source string) (passed, error) {
	key := username
	if ValidateUsername(username) != nil {
		key = invalidNameKey
	}
	slot, err := s.store.ReserveSignIn(ctx, key, source)
	if err != nil {
		return passed{}, err
	}
	if !slot.Allowed {
		return passed{}, ErrRateLimited
	}
	account, err := s.store.AccountByUsername(ctx, username)
	if errors.Is(err, authstate.ErrNoAccount) {
		s.verify(s.decoyHash, password)
		return passed{}, ErrUnauthenticated
	}
	if err != nil {
		return passed{}, err
	}
	if !s.verify(account.PasswordHash, password) {
		return passed{}, ErrUnauthenticated
	}
	return passed{account: account, slot: slot}, nil
}

// openSession opens a session for the account with a new, server-generated token and gives back the
// attempts of slots: only failures hold a window.
func (s *Service) openSession(ctx context.Context, account authstate.Account, slots ...authstate.SignInSlot) (SignedIn, error) {
	token, csrf := randomToken(), randomToken()
	if err := s.store.CreateSession(ctx, account.ID, digest(token), csrf); err != nil {
		return SignedIn{}, err
	}
	for _, slot := range slots {
		if err := s.store.ReleaseSignIn(ctx, slot); err != nil {
			return SignedIn{}, err
		}
	}
	return SignedIn{Token: token, CSRF: csrf, Username: account.Username}, nil
}
