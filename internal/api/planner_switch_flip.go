package api

import (
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
)

// The switch's routes, and the flip: the latest flip is read, the flip checked (checkFlip),
// written, and the switch read again.

func switchRoutes(h *switchHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: SwitchPath, Auth: authweb.BrowserSession, Handle: h.flip},
		{Method: http.MethodGet, Path: SwitchPath, Auth: authweb.SessionOrAnyBearer, Handle: h.read},
	}
}

func (h *switchHandler) flip(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var req SwitchRequest
	if err := decode(r, &req); err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a switch request")
		return
	}
	flips, err := h.apply(r.Context(), req, p)
	var refusal *SwitchRefusal
	switch {
	case errors.As(err, &refusal):
		refuse(w, refusal.Status, refusal.Reason)
		return
	case err != nil:
		h.internal(w, "flip the planner switch", err)
		return
	}
	writeJSON(w, http.StatusCreated, switchJSON(flips))
}
