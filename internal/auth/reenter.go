package auth

import (
	"context"
	"fmt"

	"underswell/internal/authstate"
)

// Reenter checks again the password of the account behind a browser session, before a credential write. It costs what a
// sign-in costs, with a limit of its own: it takes a slot from the window of the account and of the session, checks the
// password and releases the slot only on success. So a stolen session guesses no faster than a sign-in, and wrong
// sign-ins with her name, which anyone can make, do not block her. The connection's IP is not counted: the strangers of
// the same computer have it too. A bearer, or a session whose account the password does not belong to, is refused.
// Every refusal is ErrUnauthenticated or ErrRateLimited; nothing but the limit's slot is written.
func (s *Service) Reenter(ctx context.Context, p Principal, password []byte, source string) error {
	_, err := s.reenter(ctx, p, password, source)
	return err
}

// reenter is Reenter that gives the account as her password found it.
func (s *Service) reenter(ctx context.Context, p Principal, password []byte, source string) (authstate.Account, error) {
	none := authstate.Account{}
	if p.Via != ViaSession || p.AccountID == "" || p.Username == "" {
		return none, ErrUnauthenticated
	}
	// no username or address holds a parenthesis, so neither key meets one of the sign-in
	account, session := "(reenter) "+p.AccountID, fmt.Sprintf("(session) %x", p.session)
	got, err := s.passwordUnder(ctx, account, session, p.Username, password)
	if err != nil {
		return none, err
	}
	if got.account.ID != p.AccountID {
		return none, ErrUnauthenticated
	}
	return got.account, s.store.ReleaseSignIn(ctx, got.slot)
}
