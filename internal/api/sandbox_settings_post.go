package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/sandbox"
)

// The POST route's handler.

func (h *sandboxHandler) store(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	if err := authorizeSandbox(p); err != nil {
		writeRefusal(w, err)
		return
	}
	var raw map[string]json.RawMessage
	if err := decode(r, &raw); err != nil {
		refuseBody(w, err, "the body is not a sandbox settings request")
		return
	}
	req, err := parseSandboxRequest(raw)
	if err != nil {
		refuse(w, http.StatusBadRequest, "the body is not a sandbox settings request")
		return
	}
	next, err := h.apply(r.Context(), req, p)
	var ref *SandboxRefusal
	switch {
	case errors.As(err, &ref):
		if ref.Already {
			tell(w, did.Already, "", "")
		}
		writeJSON(w, ref.Status, ref.Body)
		return
	case err != nil:
		h.internal(w, "store the sandbox settings", err)
		return
	}
	tell(w, did.Done, "", "")
	m := h.measure()
	out := sandboxSettingsJSON(next, m)
	if d := m.Disk; d != nil && int64(m.Slots)*next.ScratchBytes+sandbox.ScratchReserveBytes > d.AvailBytes {
		out["warning"] = fmt.Sprintf("%d slots at this value and the reserve do not fit the free space: some starts will wait for disk room", m.Slots)
	}
	writeJSON(w, http.StatusOK, out)
}

func writeRefusal(w http.ResponseWriter, err error) {
	var ref *SandboxRefusal
	if errors.As(err, &ref) {
		writeJSON(w, ref.Status, ref.Body)
	}
}

func sandboxRoutes(h *sandboxHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: SandboxSettingsPath, Auth: authweb.BrowserSession, Act: did.SandboxLimitsSet, Handle: h.store},
		{Method: http.MethodGet, Path: SandboxSettingsPath, Auth: authweb.SessionOrAnyBearer, Handle: h.read},
	}
}
