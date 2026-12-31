package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// The POST stores one revision for a signed-in person's browser session, authorized before the body is read or the
// store is touched, and answers the current settings, with a warning when the slots could not all start at the new
// value.

// authorizeSandbox lets only a signed-in person's browser session store a revision.
func authorizeSandbox(p auth.Principal) error {
	if !p.Person() {
		return refusal(http.StatusForbidden, "only a signed-in person's browser session can change the sandbox settings")
	}
	return nil
}

// apply authorizes p before any read, reads the current revision, checks the request, stores it and reads the current revision again.
func (h *sandboxHandler) apply(ctx context.Context, req sandboxRequest, p auth.Principal) (storage.StoredSandboxSettings, error) {
	cur, next, err := h.change(ctx, req, p)
	if err != nil {
		return cur, err
	}
	if h.sink != nil { // told outside the lock: a log that does not take its line holds no other change back
		h.log.Info(fmt.Sprintf("settings: /tmp per tool container %g GiB -> %g GiB (revision %d, account %s: %s)",
			float64(cur.ScratchBytes)/(1<<30), float64(next.ScratchBytes)/(1<<30), next.ID, p.AccountID, req.Reason))
	}
	return next, nil
}

// change stores the revision, reads it back and publishes it, one change at a time. With an error, what was current is the first answer.
func (h *sandboxHandler) change(ctx context.Context, req sandboxRequest, p auth.Principal) (cur, next storage.StoredSandboxSettings, err error) {
	h.changing.Lock()
	defer h.changing.Unlock()
	cur, err = h.reads.CurrentSandboxSettings(ctx)
	if err != nil {
		return cur, next, err
	}
	if err := checkSandbox(req, cur, h.measure()); err != nil {
		var ref *SandboxRefusal
		if errors.As(err, &ref) && req.ScratchBytes == cur.ScratchBytes {
			ref.Already = ref.Already || ref.Status == http.StatusConflict
		}
		return cur, next, err
	}
	rev := storage.SandboxRevision{PrevID: req.PrevID, ScratchBytes: req.ScratchBytes, Source: "console", AccountID: p.AccountID, Reason: req.Reason}
	switch err := h.writes.Store(ctx, rev); {
	case errors.Is(err, storage.ErrSandboxSettingsMoved):
		moved := refusal(http.StatusConflict, "the sandbox settings moved: read them again")
		now, readErr := h.reads.CurrentSandboxSettings(ctx)
		moved.Already = readErr == nil && req.ScratchBytes == now.ScratchBytes
		return cur, next, moved
	case errors.Is(err, storage.ErrSandboxSettingsRefused):
		return cur, next, refusal(http.StatusUnprocessableEntity, "the sandbox settings refused the revision")
	case err != nil:
		return cur, next, err
	}
	next, err = h.reads.CurrentSandboxSettings(ctx)
	if err != nil {
		return next, next, err
	}
	if h.sink != nil {
		h.sink.Replace(next.ScratchBytes)
	}
	return cur, next, nil
}
