package auth

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/authstate"
)

// The optional TOTP of an account: only uw-auth, on the host, calls these, with the account's
// password.
var (
	// ErrTOTPAlreadyOn refuses a turn-on, or the enrollment URI, of an account whose TOTP is on.
	ErrTOTPAlreadyOn = errors.New("TOTP is already on for this account")
	// ErrTOTPAlreadyOff refuses a turn-off of an account whose TOTP is off.
	ErrTOTPAlreadyOff = errors.New("TOTP is already off for this account")
)

// passwordAccount reads the account and checks its password; an unknown name costs a decoy check.
func (s *Service) passwordAccount(ctx context.Context, username string, password []byte) (authstate.Account, error) {
	account, err := s.store.AccountByUsername(ctx, username)
	if errors.Is(err, authstate.ErrNoAccount) {
		s.verify(s.decoyHash, password)
		return authstate.Account{}, ErrUnauthenticated
	}
	if err != nil {
		return authstate.Account{}, err
	}
	if !s.verify(account.PasswordHash, password) {
		return authstate.Account{}, ErrUnauthenticated
	}
	return account, nil
}

// TOTPEnrollment returns the otpauth URI of an account whose TOTP is off. It changes nothing: TOTP
// stays off until TurnTOTPOn gets a valid code. The secret is the one stored at creation.
func (s *Service) TOTPEnrollment(ctx context.Context, username string, password []byte) (string, error) {
	account, err := s.passwordAccount(ctx, username, password)
	if err != nil {
		return "", err
	}
	if !account.TOTPOff {
		return "", ErrTOTPAlreadyOn
	}
	secret, err := s.sealer.Open(account.ID, account.TOTPSealed)
	if err != nil {
		return "", fmt.Errorf("open the TOTP secret: %w", err)
	}
	return enrollmentURI(account.Username, secret), nil
}
