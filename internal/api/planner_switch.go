package api

import (
	"context"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// The Planner switch. The POST flips it, for a signed-in person's browser session only
// (planner_switch_flip.go); the GET reads it and writes nothing.

// SwitchPath is the switch's route; switchHistory is how many flips a read returns.
const (
	SwitchPath    = "/api/planner/switch"
	switchHistory = 20
)

type switchReads interface {
	SwitchFlips(ctx context.Context, project string, limit int) ([]storage.StoredSwitchFlip, error)
}

type switchWrites interface {
	Flip(ctx context.Context, f storage.SwitchFlip) error
}

type switchHandler struct {
	*handler
	reads  switchReads
	writes switchWrites
	wake   func() // the sequencer's wake after a stored flip to on
}

// SwitchRequest is a flip: the new state, the latest flip it replaces (0 for none) and why.
type SwitchRequest struct {
	State  string `json:"state"`
	PrevID int64  `json:"prev_id"`
	Reason string `json:"reason"`
}

func (h *switchHandler) read(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	flips, err := h.reads.SwitchFlips(r.Context(), h.project.Name, switchHistory)
	if err != nil {
		h.internal(w, "read the planner switch", err)
		return
	}
	writeJSON(w, http.StatusOK, switchJSON(flips))
}

// switchJSON is the state the flips give, the latest flip's id (0 for none) and the flips.
func switchJSON(flips []storage.StoredSwitchFlip) map[string]any {
	latest := int64(0)
	if len(flips) > 0 {
		latest = flips[0].ID
	}
	list := make([]map[string]any, 0, len(flips))
	for _, f := range flips {
		list = append(list, map[string]any{"id": f.ID, "prev_id": f.PrevID, "state": f.State,
			"account_id": f.AccountID, "reason": f.Reason, "flipped_at": stamp(f.FlippedAt)})
	}
	return map[string]any{"state": storage.SwitchState(flips, nil), "latest_id": latest, "flips": list}
}

// checkFlip checks a flip against the latest flip before the write. SW4b: a flip is checked before
// the write. (checked)
func checkFlip(req SwitchRequest, latest []storage.StoredSwitchFlip, p auth.Principal) (flip storage.SwitchFlip, status int, reason string, already bool) {
	if !p.Person() {
		return storage.SwitchFlip{}, http.StatusForbidden, "only a signed-in person's browser session can flip the switch", false
	}
	if req.State != "on" && req.State != "off" {
		return storage.SwitchFlip{}, http.StatusUnprocessableEntity, "state must be on or off", false
	}
	if len(req.Reason) < 1 || len(req.Reason) > 512 {
		return storage.SwitchFlip{}, http.StatusUnprocessableEntity, "reason must be 1 to 512 bytes", false
	}
	latestID := int64(0)
	if len(latest) > 0 {
		latestID = latest[0].ID
	}
	if req.PrevID != latestID {
		return storage.SwitchFlip{}, http.StatusConflict, "the switch moved: read it again", req.State == storage.SwitchState(latest, nil)
	}
	if req.State == storage.SwitchState(latest, nil) {
		return storage.SwitchFlip{}, http.StatusUnprocessableEntity, switchThere, true
	}
	return storage.SwitchFlip{PrevID: req.PrevID, State: req.State, AccountID: p.AccountID, Reason: req.Reason}, 0, "", false
}
