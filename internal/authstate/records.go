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
	// ErrAccountChanged refuses a write: the account was removed, or its way in changed, since it was read.
	ErrAccountChanged = errors.New("the account changed meanwhile")

	ErrNameTaken        = errors.New("this name is taken")
	ErrAddressTaken     = errors.New("this address is taken")
	ErrNoLink           = errors.New("no such open invitation or link")
	ErrFirstAccountLink = errors.New("nobody signed in as another makes a password link for the first account")

	ErrOneself           = errors.New("an account cannot do this to itself")
	ErrFirstAccountStays = errors.New("the first account cannot be removed")
)

// The limits of sign-in attempts in a five-minute window: the five for an account, and thirty for a source,
// because behind the forwarder everybody comes from one address (users design v3, section 2).
const (
	SignInLimit       = 5
	SourceSignInLimit = 30
)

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
	// OnPage says that the setup page makes the account, so that the store writes its line with it. The machine's
	// command writes its own.
	OnPage bool
}

// Account is an account as stored. TOTPOff says that its sign-in asks for no TOTP code.
type Account struct {
	ID, Username, PasswordHash string
	TOTPSealed                 []byte
	TOTPOff                    bool
	// CredentialVersion rises with a new password and with TOTP on or off (users design v3, rule 1).
	CredentialVersion int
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
	SessionDigest       []byte // of the console session that asks; nil from the machine
	TTL                 time.Duration
}

// BearerRecord is a live bearer token.
type BearerRecord struct {
	AccountID, Username, Kind string
	SecretDigest              []byte
}

// NewLink is a link to store (users design v3, section 4A). An invitation has a Username and, if there is one, an
// Email; with Replaces it takes both from that open invitation, which it ends. A password link has an AccountID.
type NewLink struct {
	ID, Purpose     string // Purpose is "invite" or "password"
	AccountID       string
	Username, Email string
	Replaces        string
	KeyDigest       []byte
	ActorID         string // the signed-in person who makes it
	Session         []byte // the digest of the session she asks with
	Via             string // as in acts
	// Mail asks that the link be mailed when it has an address: it is stored waiting, and To gets that address.
	Mail bool
	To   *string
}

// LinkState is what the holder of a key may know of her link (users design v3, section 2): State is "open", "used" or
// "gone"; Purpose and Username are set unless it is gone. Unknown, ended and replaced keys are all gone.
type LinkState struct{ State, Purpose, Username, InvitedBy string }

// Invitee is the account that entering by an invitation makes: her name and address are the link's. Her TOTP is off.
type Invitee struct {
	ID, PasswordHash string
	TOTPSealed       []byte
}

// Joined is the account made. AddressTaken says that the invitation's address was somebody's by then: she has none.
type Joined struct {
	Username     string
	AddressTaken bool
}

// AddressChange is a person's own change of her address: the account as her password found it, the session she asks
// with, and, when a mail is to confirm the address, the link to store.
type AddressChange struct {
	AccountID string
	Version   int
	Session   []byte
	Email     string
	LinkID    string // empty: the address counts at once
	KeyDigest []byte
}
