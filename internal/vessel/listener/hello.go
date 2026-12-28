package listener

import (
	"net/http"
	"time"

	"underswell/internal/vessel/runnertoken"
	"underswell/internal/vessel/wire"
)

// decode reads a protocol 1 message strictly; anything else is 400.
func decode(w http.ResponseWriter, body []byte, v any, protocol func() int) bool {
	if err := wire.Decode(body, v); err != nil || protocol() != wire.Protocol {
		refuse(w, http.StatusBadRequest, "not a protocol 1 message")
		return false
	}
	return true
}

func (l *listener) failed(w http.ResponseWriter, what string, err error) {
	l.Log.Error("vessel listener", "what", what, "error", err.Error())
	refuse(w, http.StatusInternalServerError, "internal error")
}

// hello appends the live report and names the runner, the instance and what it holds.
func (l *listener) hello(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, body []byte) {
	var h wire.Hello
	if !decode(w, body, &h, func() int { return h.Protocol }) {
		return
	}
	if err := l.Store.Report(r.Context(), run.RunnerID, body); err != nil {
		l.failed(w, "hello report", err)
		return
	}
	instance, err := l.Store.Instance(r.Context())
	if err != nil {
		l.failed(w, "hello instance", err)
		return
	}
	held, err := l.Store.Outstanding(r.Context(), run.RunnerID)
	if err != nil {
		l.failed(w, "hello outstanding", err)
		return
	}
	reply(w, http.StatusOK, wire.HelloReply{Protocol: wire.Protocol, RunnerID: run.RunnerID, ServerInstanceID: instance,
		ServerTime: time.Now().UTC(), TokenExpiry: run.ExpiresAt, Outstanding: held})
}

// claim repeats the claim statements about every Poll until an execution or the end of the wait
// (at most wire.MaxWaitSeconds), holding no transaction across it. Nothing is 204.
func (l *listener) claim(w http.ResponseWriter, r *http.Request, run runnertoken.Runner, body []byte) {
	var c wire.Claim
	if !decode(w, body, &c, func() int { return c.Protocol }) {
		return
	}
	if !wire.IsUUID(c.ClaimID) {
		refuse(w, http.StatusBadRequest, "the claim id must be a UUID")
		return
	}
	deadline := time.Now().Add(time.Duration(min(max(c.WaitSeconds, 0), wire.MaxWaitSeconds)) * time.Second)
	for c.MaxTimeoutSeconds >= 1 {
		x, ok, err := l.Store.Claim(r.Context(), run.RunnerID, c.ClaimID, c.MaxTimeoutSeconds)
		if err != nil {
			l.failed(w, "claim", err)
			return
		}
		if ok {
			reply(w, http.StatusOK, x)
			return
		}
		if !time.Now().Before(deadline) {
			break
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(l.Poll):
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
