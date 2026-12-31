package auth

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/authstate"
)

// TurnTOTPOn turns TOTP on for an account whose TOTP is off, when code is valid now. The code's
// step becomes the last accepted one, so that code cannot then sign in.
func (s *Service) TurnTOTPOn(ctx context.Context, username string, password []byte, code string) error {
	account, err := s.passwordAccount(ctx, username, password)
	if err != nil {
		return err
	}
	if !account.TOTPOff {
		return ErrTOTPAlreadyOn
	}
	secret, err := s.sealer.Open(account.ID, account.TOTPSealed)
	if err != nil {
		return fmt.Errorf("open the TOTP secret: %w", err)
	}
	step, ok := MatchTOTP(secret, code, s.clock())
	if !ok {
		return ErrUnauthenticated
	}
	done, err := s.store.TurnTOTPOn(ctx, account.ID, account.CredentialVersion, step)
	if errors.Is(err, authstate.ErrAccountChanged) {
		return ErrUnauthenticated
	}
	if err != nil {
		return err
	}
	if !done {
		return ErrUnauthenticated
	}
	return nil
}
