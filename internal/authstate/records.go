// Package authstate defines the values exchanged by auth policy and its storage adapter.
// It has no database or transport dependency.
package authstate

import (
	"errors"
	"time"
)

var (
	ErrNoAccount          = errors.New("no such account")
	ErrFirstAccountExists = errors.New("the first account already exists")
	ErrNoSession          = errors.New("no live session")
	ErrNoBearer           = errors.New("no live bearer token")
	ErrBearerTTL          = errors.New("a bearer token lives more than 0 and at most 7 days")
	ErrBearerKind         = errors.New("a bearer token's kind is cli, pm or agent")
)

// SignInLimit is the limit per account and per source in a five-minute window.
const SignInLimit = 5

// MaxBearerTTL is the lifetime cap; migration 010 holds it too.
const MaxBearerTTL = 7 * 24 * time.Hour

// DefaultBearerTTL is the lifetime uw-auth mints for without --ttl; kept apart from the cap, though
// today as long.
const DefaultBearerTTL = 168 * time.Hour

// MaxBearerTTLSeconds is MaxBearerTTL in whole seconds, as the refusals of a ttl print it (the
// texts derive from the one cap).
func MaxBearerTTLSeconds() int64 { return int64(MaxBearerTTL / time.Second) }

// ValidateBearerTTL answers the lifetime policy for both issuance and its adapters.
func ValidateBearerTTL(ttl time.Duration) error {
	if ttl <= 0 || ttl > MaxBearerTTL {
		return ErrBearerTTL
	}
	return nil
}

// ValidateBearerKind is ErrBearerKind unless kind is exactly "cli", "pm" or "agent" (migration
// 013).
func ValidateBearerKind(kind string) error {
	if kind != "cli" && kind != "pm" && kind != "agent" {
		return ErrBearerKind
	}
	return nil
}

// NewAccount is the first account (the only way an account is created in C5). TOTPOff makes it an
// account without the TOTP second factor; its zero value keeps TOTP on.
type NewAccount struct {
	ID, Username, PasswordHash string
	TOTPSealed                 []byte
	TOTPOff                    bool
}

// Account is an account as stored. TOTPOff says that its sign-in asks for no TOTP code.
type Account struct {
	ID, Username, PasswordHash string
	TOTPSealed                 []byte
	TOTPOff                    bool
}

// SignInSlot identifies the exact windows charged for one attempt. Policy reads Allowed;
// the adapter uses the immutable reservation details to release a successful attempt.
type SignInSlot struct {
	Allowed                     bool
	account, source             string
	accountWindow, sourceWindow time.Time
}

// NewSignInSlot records the result of reserving the two windows.
func NewSignInSlot(allowed bool, account, source string, accountWindow, sourceWindow time.Time) SignInSlot {
	return SignInSlot{allowed, account, source, accountWindow, sourceWindow}
}

// Reservation returns the keys and window starts that must match when releasing the slot.
func (s SignInSlot) Reservation() (account string, accountWindow time.Time, source string, sourceWindow time.Time) {
	return s.account, s.accountWindow, s.source, s.sourceWindow
}

// SessionRecord is a live session. First says that its account is the first account, the owner.
// IdleExpires is when it ends unless an activity renews it, AbsoluteExpires when it ends at the latest
// (session_live, migration 016); TOTP says that its account signs in with a TOTP code (console v2 S3b).
type SessionRecord struct {
	AccountID, Username, CSRF    string
	First                        bool
	IdleExpires, AbsoluteExpires time.Time
	TOTP                         bool
}

// NewBearer is a token to store. Its kind is "cli", "pm" or "agent".
type NewBearer struct {
	ID, AccountID, Kind string
	SecretDigest        []byte
	TTL                 time.Duration
}

// BearerRecord is a live bearer token.
type BearerRecord struct {
	AccountID, Username, Kind string
	SecretDigest              []byte
}
