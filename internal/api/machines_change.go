package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/machines"
)

func (h *machineHandler) row(w http.ResponseWriter, r *http.Request, m machines.Machine) {
	writeJSON(w, http.StatusOK, h.machines.Row(r.Context(), m))
}

// bare is a request that takes no body, or the page's empty object.
func bare(w http.ResponseWriter, r *http.Request) bool {
	b, err := io.ReadAll(r.Body)
	if ok := err == nil && (len(b) == 0 || string(b) == "{}"); ok {
		return true
	}
	refuse(w, http.StatusBadRequest, "the request takes no body")
	return false
}

func (h *machineHandler) checkMachine(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	if !bare(w, r) || !h.there(w) {
		return
	}
	m, err := h.machines.Check(r.Context(), r.PathValue("id"))
	if err != nil {
		h.machineFailed(w, "check a machine", err)
		return
	}
	tellThing(w, did.Done, machineThing(m.ID, m.Name))
	h.row(w, r, m)
}

func (h *machineHandler) removeMachine(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	if !bare(w, r) || !h.there(w) {
		return
	}
	name := h.machines.Name(r.PathValue("id")) // the row is gone after the removal
	projects, unread, err := h.machines.Remove(r.Context(), r.PathValue("id"))
	if errors.Is(err, machines.ErrBusy) {
		refuse(w, http.StatusConflict, machines.ErrBusy.Error()+": "+strings.Join(projects, ", "))
		return
	}
	if errors.Is(err, machines.ErrUnknown) {
		tell(w, did.Already, "", "") // it is not there: nothing was refused
	}
	if err != nil {
		h.machineFailed(w, "remove a machine", err)
		return
	}
	tellThing(w, did.Done, machineThing(r.PathValue("id"), name))
	answer := map[string]any{}
	if len(projects) > 0 {
		answer["keys_left"] = projects
	}
	if unread {
		answer["keys_unread"] = true
	}
	writeJSON(w, http.StatusOK, answer)
}

// acceptMachine takes a new fingerprint over the one that the page showed; when that one is no longer it, the row
// of now comes with the refusal.
func (h *machineHandler) acceptMachine(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	tell(w, did.Refused, "", "") // until the part that does the work says otherwise
	var body struct {
		Was         string `json:"was"`
		Fingerprint string `json:"fingerprint"`
	}
	if err := decode(r, &body); err != nil {
		refuseBody(w, err, "body must be {was, fingerprint}")
		return
	}
	if !h.there(w) {
		return
	}
	m, err := h.machines.Accept(r.Context(), r.PathValue("id"), body.Was, body.Fingerprint)
	if errors.Is(err, machines.ErrMoved) {
		if body.Fingerprint != "" && (body.Fingerprint == m.KeyPrint || body.Fingerprint == machines.Fingerprint(m.HostKey)) {
			tellThing(w, did.Already, machineThing(m.ID, m.Name))
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": machines.ErrMoved.Error(), "machine": h.machines.Row(r.Context(), m)})
		return
	}
	if err != nil {
		h.machineFailed(w, "accept a fingerprint", err)
		return
	}
	tellThing(w, did.Done, machineThing(m.ID, m.Name))
	// The volumes before the row: a project published in between is in one of the two.
	left, unread := h.machines.Copies(r.Context(), m)
	view := h.machines.Row(r.Context(), m)
	view.KeysLeft, view.KeysUnread = left, unread
	view.OpenAgain = view.Projects
	writeJSON(w, http.StatusOK, view)
}
