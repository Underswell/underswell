package auth

import (
	"context"
	"time"

	"underswell/internal/authstate"
)

// Store is the auth service's storage port. The PostgreSQL adapter implements the approved
// atomic statements; policy needs neither its pool nor its database driver.
type Store interface {
	CreateFirstAccount(context.Context, authstate.NewAccount) error
	AccountsExist(context.Context) (bool, error)
	AccountByUsername(context.Context, string) (authstate.Account, error)
	AcceptTOTPStep(context.Context, string, int64) (bool, error)
	TurnTOTPOn(context.Context, string, int, int64) (bool, error)
	TurnTOTPOff(context.Context, string, int) (bool, error)
	ReserveSignIn(context.Context, string, string) (authstate.SignInSlot, error)
	ReleaseSignIn(context.Context, authstate.SignInSlot) error
	CreateSession(context.Context, string, int, []byte, string) error
	LiveSession(context.Context, []byte) (authstate.SessionRecord, error)
	RenewSession(context.Context, []byte) (bool, error)
	RevokeSession(context.Context, []byte) (bool, error)
	Members(context.Context) ([]authstate.Member, error)
	Membership(context.Context) ([]authstate.Member, []authstate.Invitation, error)
	MakeLink(context.Context, authstate.NewLink) error
	ChangeAddress(context.Context, authstate.AddressChange) error
	OwnProfile(context.Context, string) (authstate.OwnProfile, error)
	ConfirmAddress(context.Context, []byte) (string, string, error)
	AskConfirmationAtEntry(context.Context, string, string, []byte) (string, error)
	ForgotPassword(context.Context, string, string, []byte) (string, bool, error)
	EnterByInvitation(context.Context, []byte, authstate.Invitee) (authstate.Joined, error)
	LinkState(context.Context, []byte) (authstate.LinkState, error)
	CancelInvitation(context.Context, string, string, []byte, string) error
	RemoveAccount(context.Context, string, []byte, string) error
	ChangePassword(context.Context, string, int, []byte, string) (int, error)
	PasswordByLink(context.Context, []byte, string) (authstate.Account, error)
	CreateBearer(context.Context, authstate.NewBearer) (time.Time, error)
	LiveBearer(context.Context, string) (authstate.BearerRecord, error)
	RevokeBearer(context.Context, string, string) (bool, error)
}
