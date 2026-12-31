package auth

import (
	"context"
	"crypto/rand"

	"underswell/internal/onekey"
)

// Forgot makes the password link of "I forgot", to be mailed: the empty link when there is none to send, whatever
// the reason. It is asked in the background only, never while the person at the door waits.
func (s *Service) Forgot(ctx context.Context, username string) (Link, error) {
	if ValidateUsername(username) != nil {
		return Link{}, nil
	}
	key, err := onekey.NewCode(rand.Reader)
	if err != nil {
		return Link{}, err
	}
	id := newUUID()
	to, ok, err := s.store.ForgotPassword(ctx, username, id, onekey.Sum(key))
	if err != nil || !ok {
		return Link{}, err
	}
	return Link{ID: id, Key: key, Email: to}, nil
}
