package auth

import "context"

// Reenter checks again the password of the account behind a browser session, before a credential write. It costs what
// a sign-in costs: it takes a slot from the limit of the username and the source (the connection's IP), checks the
// password (an unknown name against the decoy hash) and releases the slot only on success, so a stolen session
// guesses no faster than a sign-in. A bearer, or a session whose account the password does not belong to, is refused.
// Every refusal is ErrUnauthenticated or ErrRateLimited; nothing but the limit's slot is written.
func (s *Service) Reenter(ctx context.Context, p Principal, password []byte, source string) error {
	if p.Via != ViaSession || p.AccountID == "" || p.Username == "" {
		return ErrUnauthenticated
	}
	got, err := s.firstFactor(ctx, p.Username, password, source)
	if err != nil {
		return err
	}
	if got.account.ID != p.AccountID {
		return ErrUnauthenticated
	}
	return s.store.ReleaseSignIn(ctx, got.slot)
}
