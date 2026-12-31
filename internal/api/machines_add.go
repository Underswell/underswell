package api

import (
	"net/http"
	"strings"
	"underswell/internal/did"

	"underswell/internal/auth"
)

func (h *machineHandler) lookMachine(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	var body struct {
		Address string `json:"address"`
		Key     string `json:"key"`
	}
	if err := decode(r, &body); err != nil {
		refuseBody(w, err, "body must be {address, key}")
		return
	}
	if !h.there(w) {
		return
	}
	found, err := h.machines.Look(r.Context(), body.Address, body.Key)
	if err != nil {
		h.machineFailed(w, "look at a machine", err)
		return
	}
	tellThing(w, did.Done, machineThing("", body.Address))
	kind := ""
	if f := strings.Fields(found.HostKey); len(f) > 1 {
		kind = f[1]
	}
	writeJSON(w, http.StatusOK, map[string]string{"system": found.System, "version": found.Version, "fingerprint": found.Fingerprint, "key_type": kind})
}

func (h *machineHandler) addMachine(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	var body struct {
		Name        string `json:"name"`
		Address     string `json:"address"`
		Key         string `json:"key"`
		Fingerprint string `json:"fingerprint"`
	}
	if err := decode(r, &body); err != nil {
		refuseBody(w, err, "body must be {name, address, key, fingerprint}")
		return
	}
	if !h.there(w) {
		return
	}
	m, err := h.machines.Add(r.Context(), body.Name, body.Address, body.Key, body.Fingerprint)
	if err != nil {
		h.machineFailed(w, "add a machine", err)
		return
	}
	tellThing(w, did.Done, machineThing(m.ID, m.Name))
	h.row(w, r, m)
}
