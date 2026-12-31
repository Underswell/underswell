package auth

import (
	"context"
	"crypto/rand"
	"errors"

	"underswell/internal/authstate"
	"underswell/internal/onekey"
)

// ChangeEmail changes the person's own address, after her password. With byMail nothing changes yet: the link it
// gives back is mailed to the new address, and using it confirms it. Else it counts at once, not confirmed, and the
// link is empty.
func (s *Service) ChangeEmail(ctx context.Context, p Principal, password []byte, source, email string, byMail bool) (Link, error) {
	if err := ValidateEmail(email); err != nil {
		return Link{}, err
	}
	account, err := s.reenter(ctx, p, password, source)
	if errors.Is(err, errNoSuchName) { // she was removed after her session was read: it is not a wrong password
		err = authstate.ErrAccountChanged
	}
	if err != nil {
		return Link{}, err
	}
	c := authstate.AddressChange{AccountID: p.AccountID, Version: account.CredentialVersion, Session: []byte(p.session), Email: email}
	var link Link
	if byMail {
		key, err := onekey.NewCode(rand.Reader)
		if err != nil {
			return Link{}, err
		}
		link = Link{ID: newUUID(), Key: key, Email: email}
		c.LinkID, c.KeyDigest = link.ID, onekey.Sum(key)
	}
	if err := s.store.ChangeAddress(ctx, c); err != nil {
		return Link{}, err // a session that ended, or a change meanwhile, is told as it is
	}
	return link, nil
}

// Confirmed is an address that now counts, confirmed; Former is the confirmed one it replaced, to be told.
type Confirmed struct{ Username, Former string }

// ConfirmEmail uses the link mailed to a new address. It signs nobody in.
func (s *Service) ConfirmEmail(ctx context.Context, key string) (Confirmed, error) {
	if !onekey.ParseCode(key) {
		return Confirmed{}, authstate.ErrNoLink
	}
	name, former, err := s.store.ConfirmAddress(ctx, onekey.Sum(key))
	return Confirmed{Username: name, Former: former}, err
}

// AskConfirmation makes the link that confirms the address of a person who has just entered: the empty link when she
// has none to confirm.
func (s *Service) AskConfirmation(ctx context.Context, accountID string) (Link, error) {
	key, err := onekey.NewCode(rand.Reader)
	if err != nil {
		return Link{}, err
	}
	id := newUUID()
	email, err := s.store.AskConfirmationAtEntry(ctx, accountID, id, onekey.Sum(key))
	if err != nil || email == "" {
		return Link{}, err
	}
	return Link{ID: id, Key: key, Email: email}, nil
}
