package listener

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"underswell/internal/vessel/runnertoken"
	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

var phaseRE = regexp.MustCompile("^[a-z_]{0,32}$")

// stored maps a store refusal to its status: 404 not held, 409 settled otherwise, 422 mismatch.
func (l *listener) stored(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, vesselstate.ErrNotFound):
		refuse(w, http.StatusNotFound, "not found")
	case errors.Is(err, vesselstate.ErrConflict):
		refuse(w, http.StatusConflict, err.Error())
	case errors.Is(err, vesselstate.ErrInvalid):
		refuse(w, http.StatusUnprocessableEntity, err.Error())
	default:
		l.failed(w, what, err)
	}
}

func (l *listener) input(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, _ []byte) {
	b, err := l.Store.Input(r.Context(), run.RunnerID, r.PathValue("id"), r.PathValue("name"))
	if err != nil {
		l.stored(w, "input", err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(b)
}

func (l *listener) heartbeat(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, body []byte) {
	var h wire.Heartbeat
	if !decode(w, body, &h, func() int { return h.Protocol }) {
		return
	}
	if !phaseRE.MatchString(h.Phase) {
		refuse(w, http.StatusBadRequest, "bad phase")
		return
	}
	cancel, settled, err := l.Store.Heartbeat(r.Context(), run.RunnerID, r.PathValue("id"), h.Phase)
	if err != nil {
		l.stored(w, "heartbeat", err)
		return
	}
	reply(w, http.StatusOK, wire.HeartbeatReply{CancelRequested: cancel, Settled: settled})
}

// result stores a delivery with a context detached from the request: 200 with the ack, also on a
// redelivery of the same bytes.
func (l *listener) result(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, body []byte) {
	var d wire.Delivery
	if !decode(w, body, &d, func() int { return d.Protocol }) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer cancel()
	ack, err := l.Store.Deliver(ctx, run.RunnerID, r.PathValue("id"), d)
	if err != nil {
		l.stored(w, "result", err)
		return
	}
	reply(w, http.StatusOK, ack)
}
