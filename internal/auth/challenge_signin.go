package auth

import "context"

// Started is the first step of the JSON sign-in: a session, or, for an account with TOTP on that sent
// no code, only a Challenge.
type Started struct {
	SignedIn
	Challenge string
}

// Start is SignIn for POST /auth/sign-in, but the right password, TOTP on and no code open a challenge
// (32 random bytes) and no session; that attempt stays charged until the code opens the session.
func (s *Service) Start(ctx context.Context, username string, password []byte, code, source string) (Started, error) {
	first, err := s.firstFactor(ctx, username, password, source)
	if err != nil {
		return Started{}, err
	}
	if code == "" && !first.account.TOTPOff {
		value, now := randomToken(), s.clock()
		s.pending.open(value, pending{accountID: first.account.ID, username: first.account.Username, version: first.account.CredentialVersion, slot: first.slot, expires: now.Add(ChallengeTTL)}, now)
		return Started{Challenge: value}, nil
	}
	if err := s.secondFactor(ctx, first.account, code); err != nil {
		return Started{}, err
	}
	signed, err := s.openSession(ctx, first.account, first.slot)
	return Started{SignedIn: signed}, err
}
