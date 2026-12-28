package auth

import (
	"context"
	"fmt"

	"underswell/internal/authstate"
)

// secondFactor checks the code of an account whose TOTP is on and records its step (replay guard);
// with TOTP off any code is ignored.
func (s *Service) secondFactor(ctx context.Context, account authstate.Account, code string) error {
	if account.TOTPOff {
		return nil
	}
	secret, err := s.sealer.Open(account.ID, account.TOTPSealed)
	if err != nil {
		return fmt.Errorf("open the TOTP secret: %w", err)
	}
	step, ok := MatchTOTP(secret, code, s.clock())
	if !ok {
		return ErrUnauthenticated
	}
	accepted, err := s.store.AcceptTOTPStep(ctx, account.ID, step)
	if err != nil {
		return err
	}
	if !accepted {
		return ErrUnauthenticated
	}
	return nil
}
