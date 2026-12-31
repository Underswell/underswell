package console

import (
	"errors"
	"net/http"
	"strconv"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/did"
)

// The Planner switch on today's console. The page shows the state, the last flips, a reason field
// and one ON or OFF button. Its form posts with the session's CSRF header to the console's route,
// which flips through the API's one flip (api.Console.FlipSwitch): the POST route's checks and
// write port.

// plannerData is the switch's page: the switch and the state its button flips to.
type plannerData struct {
	page
	Switch api.SwitchView
	Next   string
}

func (h *handler) plannerPage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	v, err := h.runs.Switch(r.Context())
	if err != nil {
		h.internal(w, "read the planner switch", err)
		return
	}
	next := "on"
	if v.State == "on" {
		next = "off"
	}
	h.render(w, http.StatusOK, "planner", plannerData{page: newPage(p), Switch: v, Next: next})
}

// P5a3: the form flips through the API's one flip. (checked)
func (h *handler) flipSwitch(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	say(w, did.Refused, "", "")
	fields, ok := h.form(w, r, "state", "prev_id", "reason")
	if !ok {
		return
	}
	prevID, err := strconv.ParseInt(fields["prev_id"], 10, 64)
	if err != nil {
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return
	}
	_, err = h.runs.FlipSwitch(r.Context(), p, api.SwitchRequest{State: fields["state"], PrevID: prevID, Reason: fields["reason"]})
	var refusal *api.SwitchRefusal
	switch {
	case errors.As(err, &refusal):
		if refusal.Already {
			say(w, did.Already, "", "")
		}
		h.message(w, refusal.Status, refusal.Reason)
	case err != nil:
		h.internal(w, "flip the planner switch", err)
	default:
		say(w, did.Done, "", "")
		w.Header().Set("HX-Redirect", PlannerPath)
		w.WriteHeader(http.StatusNoContent)
	}
}
