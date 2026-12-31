package auth

import (
	"context"
	"errors"
	"sync"

	"underswell/internal/authstate"
	"underswell/internal/onekey"
)

// linkHashes is how many password hashes of the public link route run at once: each takes 64 MiB.
const linkHashes = 2

// turns lets one use of a key run at a time. A wait ends with its request, and an entry that nobody uses goes away.
type turns struct {
	mu   sync.Mutex
	held map[string]*turn
}

type turn struct {
	free  chan struct{} // holds one value while a use runs
	users int           // the use that runs and those that wait
}

// take waits for the key's turn and gives how to hand it on, or the error of a context that ended first.
func (t *turns) take(ctx context.Context, key string) (func(), error) {
	t.mu.Lock()
	if t.held == nil {
		t.held = map[string]*turn{}
	}
	e := t.held[key]
	if e == nil {
		e = &turn{free: make(chan struct{}, 1)}
		t.held[key] = e
	}
	e.users++
	t.mu.Unlock()
	leave := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if e.users--; e.users == 0 {
			delete(t.held, key)
		}
	}
	select {
	case e.free <- struct{}{}:
		return func() { <-e.free; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

// hashLink is the slow hash of a password chosen by a link, at most linkHashes at once.
func (s *Service) hashLink(ctx context.Context, password []byte) (string, error) {
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-s.hashing }()
	return s.hash(password)
}

// byLink hashes the password chosen with an open link of the purpose and hands the hash to store. One link is used at a
// time: who sends an open link many times at once runs one slow hash, not as many (access review of the routes).
func (s *Service) byLink(ctx context.Context, key, purpose string, password []byte, store func(hash string) error) error {
	open := func() error {
		state, err := s.LinkState(ctx, key)
		if err == nil && (state.State != "open" || state.Purpose != purpose) {
			err = authstate.ErrNoLink
		}
		return err
	}
	if err := open(); err != nil {
		return err
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	done, err := s.linkUse.take(ctx, string(onekey.Sum(key)))
	if err != nil {
		return err
	}
	defer done()
	if err := open(); err != nil { // used while this one waited: nothing is hashed
		return err
	}
	hash, err := s.hashLink(ctx, password)
	if err != nil {
		return err
	}
	return store(hash)
}

// signedByLink opens the session of who just used a link. The link's work is already stored: a session that cannot
// be opened is not a refusal of it, and is told in Unopened.
func (s *Service) signedByLink(ctx context.Context, account authstate.Account) SignedIn {
	signed, err := s.openSession(ctx, account)
	if err != nil {
		return SignedIn{Username: account.Username, Unopened: err}
	}
	return signed
}

// PasswordByLink stores the password chosen with a password link, which ends every session and token of the person,
// and signs her in. With TOTP on there is no session, only the Username: she signs in with her code. The slow
// password hash runs only after the key was found good. Once the password is stored the link is used and the answer
// is no error: without a session, Unopened says why, and she signs in.
func (s *Service) PasswordByLink(ctx context.Context, key string, password []byte) (SignedIn, error) {
	var account authstate.Account
	err := s.byLink(ctx, key, "password", password, func(hash string) (err error) {
		account, err = s.store.PasswordByLink(ctx, onekey.Sum(key), hash)
		return err
	})
	if err != nil {
		return SignedIn{}, err
	}
	if !account.TOTPOff {
		return SignedIn{Username: account.Username}, nil
	}
	return s.signedByLink(ctx, account), nil
}

// ChangePassword is the signed-in person's own new password. It asks the current one as Reenter does, ends her other
// sessions, keeps this one and her tokens, and gives how many tokens live: they run her automation.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next []byte, source string) (int, error) {
	if p.Via != ViaSession {
		return 0, ErrNeedsSession
	}
	if err := ValidatePassword(next); err != nil {
		return 0, err
	}
	account, err := s.reenter(ctx, p, current, source)
	if errors.Is(err, errNoSuchName) { // she was removed after her session was read: it is not a wrong password
		err = authstate.ErrAccountChanged
	}
	if err != nil {
		return 0, err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return 0, err
	}
	tokens, err := s.store.ChangePassword(ctx, account.ID, account.CredentialVersion, []byte(p.session), hash)
	// a session that ended, or an account that changed, meanwhile is told as it is: it is not a wrong password
	return tokens, err
}

// Remove removes another person: her sessions and tokens end at once; what she did stays, with her name. The first
// account is never removed, nor oneself.
func (s *Service) Remove(ctx context.Context, p Principal, accountID string) error {
	if p.Via != ViaSession {
		return ErrNeedsSession
	}
	return gone(s.store.RemoveAccount(ctx, p.AccountID, []byte(p.session), accountID))
}
