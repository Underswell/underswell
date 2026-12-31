package auth

import (
	"context"
	"errors"

	"underswell/internal/authstate"
)

// CompleteChallenge is POST /auth/sign-in/code. It charges the sign-in limit of the challenge's
// username (an unknown challenge: of no valid username) and of the source before anything else, then
// takes the challenge and checks the code with the replay guard. A valid code opens the session and
// gives back both attempts, the password's and its own.
func (s *Service) CompleteChallenge(ctx context.Context, value, code, source string) (SignedIn, error) {
	key := s.pending.username(value)
	if key == "" {
		key = invalidNameKey
	}
	slot, err := s.store.ReserveSignIn(ctx, key, source)
	if err != nil {
		return SignedIn{}, err
	}
	if !slot.Allowed {
		return SignedIn{}, ErrRateLimited
	}
	p, ok := s.pending.take(value, s.clock())
	if !ok {
		return SignedIn{}, ErrChallengeExpired
	}
	if p.username != key {
		// Another request had it out when the limit was charged: put it back as it was, check no code.
		p.wrong--
		s.pending.keep(value, p, s.clock())
		return SignedIn{}, ErrChallengeExpired
	}
	account, err := s.store.AccountByUsername(ctx, p.username)
	if errors.Is(err, authstate.ErrNoAccount) || err == nil && (account.ID != p.accountID || account.TOTPOff || account.CredentialVersion != p.version) {
		return SignedIn{}, ErrChallengeExpired
	}
	if err != nil {
		return SignedIn{}, err
	}
	err = s.secondFactor(ctx, account, code)
	if errors.Is(err, ErrUnauthenticated) && s.pending.keep(value, p, s.clock()) {
		return SignedIn{}, ErrInvalidCode
	}
	if errors.Is(err, ErrUnauthenticated) {
		return SignedIn{}, ErrChallengeExpired
	}
	if err != nil {
		return SignedIn{}, err
	}
	signed, err := s.openSession(ctx, account, p.slot, slot)
	if errors.Is(err, authstate.ErrAccountChanged) {
		err = ErrChallengeExpired // as when the change is seen before the code is checked
	}
	return signed, err
}
