package api

import (
	"context"
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// P5a: the switch's one flip, shared by the POST route and the console's form.

const switchThere = "the switch is already in that state"

// SwitchRefusal is a flip the switch refused: the status the POST route answers and its fixed
// text, which may be shown to the person.
type SwitchRefusal struct {
	Status  int
	Reason  string
	Already bool // the switch is in the asked state: nothing was left to do
}

func (e *SwitchRefusal) Error() string { return e.Reason }

// apply is the one flip of the POST route and of the console's form: the latest flip is read, the
// flip checked (checkFlip) and written, the sequencer woken after a stored flip to on, and the
// switch read again. A refusal is a *SwitchRefusal; any other error is a port failure whose text
// must not be shown.
func (h *switchHandler) apply(ctx context.Context, req SwitchRequest, p auth.Principal) ([]storage.StoredSwitchFlip, error) {
	latest, err := h.reads.SwitchFlips(ctx, h.project.Name, 1)
	if err != nil {
		return nil, err
	}
	f, status, reason, there := checkFlip(req, latest, p)
	if status != 0 {
		return nil, &SwitchRefusal{Status: status, Reason: reason, Already: there}
	}
	f.Project = h.project.Name
	switch err := h.writes.Flip(ctx, f); {
	case errors.Is(err, storage.ErrSwitchMoved):
		now, readErr := h.reads.SwitchFlips(ctx, h.project.Name, 1)
		return nil, &SwitchRefusal{Status: http.StatusConflict, Reason: "the switch moved: read it again",
			Already: readErr == nil && req.State == storage.SwitchState(now, nil)}
	case errors.Is(err, storage.ErrSwitchRefused):
		return nil, &SwitchRefusal{Status: http.StatusUnprocessableEntity, Reason: "the switch refused the flip"}
	case err != nil:
		return nil, err
	}
	if f.State == "on" && h.wake != nil {
		h.wake() // Event 2
	}
	return h.reads.SwitchFlips(ctx, h.project.Name, switchHistory)
}
