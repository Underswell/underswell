package auth

import (
	"context"
	"errors"

	"underswell/internal/authstate"
)

// TurnTOTPOff turns TOTP off for an account whose TOTP is on. The sealed secret is kept: turning
// TOTP on again shows the same secret (no rotation in the MVP).
func (s *Service) TurnTOTPOff(ctx context.Context, username string, password []byte) error {
	account, err := s.passwordAccount(ctx, username, password)
	if err != nil {
		return err
	}
	if account.TOTPOff {
		return ErrTOTPAlreadyOff
	}
	done, err := s.store.TurnTOTPOff(ctx, account.ID, account.CredentialVersion)
	if errors.Is(err, authstate.ErrAccountChanged) {
		return ErrUnauthenticated
	}
	if err != nil {
		return err
	}
	if !done {
		return ErrTOTPAlreadyOff
	}
	return nil
}
