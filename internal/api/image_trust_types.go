package api

import (
	"context"

	"underswell/internal/auth"
	"underswell/internal/imagetrust"
)

// The image trust routes' ports and view (dynamic sandbox slice 2; design addendum 3.4): a setting is one registry
// host, its level, a reason and who set it when. Nothing in it is a secret.

// TrustService is imagetrust.Service, the one apply the host's uw-auth shares.
type TrustService interface {
	List(ctx context.Context) ([]imagetrust.Setting, error)
	SetSeen(ctx context.Context, host, level, reason string, seen imagetrust.Seen, by imagetrust.Actor) (imagetrust.Setting, error)
	RemoveSeen(ctx context.Context, host string, seen imagetrust.Seen, by imagetrust.Actor) (imagetrust.Setting, error)
}

type trustHandler struct {
	*handler
	svc     TrustService
	reenter Reentry
}

// trustActor is the change's author: a person through her browser session.
func trustActor(p auth.Principal) imagetrust.Actor {
	return imagetrust.Actor{AccountID: p.AccountID, Via: "session"}
}

// trustView is a setting as the routes show it.
func trustView(s imagetrust.Setting) map[string]any {
	return map[string]any{"id": s.ID, "host": s.Host, "level": s.Level, "reason": s.Reason, "revision": s.Revision,
		"set_by": s.SetBy, "set_via": s.SetVia, "set_at": s.SetAt, "created_at": s.CreatedAt}
}
