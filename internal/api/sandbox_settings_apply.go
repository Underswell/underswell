package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// The POST stores one revision for the first account's browser session, authorized before the body is read or the store
// is touched, and answers the current settings, with a warning when the slots could not all start at the new value.

// authorizeSandbox lets only the first account's browser session store a revision.
func authorizeSandbox(p auth.Principal) error {
	if p.Via != auth.ViaSession || !p.First {
		return refusal(http.StatusForbidden, "only the first account's browser session can change the sandbox settings")
	}
	return nil
}

// apply authorizes p before any read, reads the current revision, checks the request, stores it and reads the current revision again.
func (h *sandboxHandler) apply(ctx context.Context, req sandboxRequest, p auth.Principal) (storage.StoredSandboxSettings, error) {
	cur, err := h.reads.CurrentSandboxSettings(ctx)
	if err != nil {
		return cur, err
	}
	if err := checkSandbox(req, cur, h.measure()); err != nil {
		return cur, err
	}
	rev := storage.SandboxRevision{PrevID: req.PrevID, ScratchBytes: req.ScratchBytes, Source: "console", AccountID: p.AccountID, Reason: req.Reason}
	switch err := h.writes.Store(ctx, rev); {
	case errors.Is(err, storage.ErrSandboxSettingsMoved):
		return cur, refusal(http.StatusConflict, "the sandbox settings moved: read them again")
	case errors.Is(err, storage.ErrSandboxSettingsRefused):
		return cur, refusal(http.StatusUnprocessableEntity, "the sandbox settings refused the revision")
	case err != nil:
		return cur, err
	}
	next, err := h.reads.CurrentSandboxSettings(ctx)
	if err == nil && h.sink != nil {
		h.sink.Replace(next.ScratchBytes)
		h.log.Info(fmt.Sprintf("settings: /tmp per tool container %g GiB -> %g GiB (revision %d, account %s: %s)",
			float64(cur.ScratchBytes)/(1<<30), float64(next.ScratchBytes)/(1<<30), next.ID, p.AccountID, req.Reason))
	}
	return next, err
}
