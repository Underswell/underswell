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
	TurnTOTPOn(context.Context, string, int64) (bool, error)
	TurnTOTPOff(context.Context, string) (bool, error)
	ReserveSignIn(context.Context, string, string) (authstate.SignInSlot, error)
	ReleaseSignIn(context.Context, authstate.SignInSlot) error
	CreateSession(context.Context, string, []byte, string) error
	LiveSession(context.Context, []byte) (authstate.SessionRecord, error)
	RenewSession(context.Context, []byte) (bool, error)
	RevokeSession(context.Context, []byte) (bool, error)
	CreateBearer(context.Context, authstate.NewBearer) (time.Time, error)
	LiveBearer(context.Context, string) (authstate.BearerRecord, error)
	RevokeBearer(context.Context, string, string) (bool, error)
}
