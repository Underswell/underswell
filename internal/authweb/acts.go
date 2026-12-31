package authweb

// The guard's part of "who did what" (users design v3, section 6): the line of a signed-in person's POST before its
// handler runs, and the result the handler left, after it.

import (
	"context"
	"net/http"
	"time"

	"underswell/internal/auth"
	"underswell/internal/did"
)

// Line is what is known when a request begins: who, by which way, what was asked and on which route.
type Line struct{ ActorID, Via, TokenID, Act, Place string }

// Acts writes the lines of the guard. The server gives the PostgreSQL adapter.
type Acts interface {
	// Begin adds the line before the work runs and returns its id.
	Begin(context.Context, Line) (int64, error)
	// End adds the result of the work.
	End(context.Context, int64, did.Result) error
}

// endTimeout is the time the result has to be stored: its own, since the browser may have gone.
const endTimeout = 5 * time.Second

// saidWriter keeps what the handler said of its work. Like statusWriter it passes on the flush and nothing else.
type saidWriter struct {
	http.ResponseWriter
	said *did.Result
}

func (w *saidWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Ended says how the work of this request ended: the part that did the work says it, never the HTTP status. The last
// word stands. Nothing said leaves the line without a result, which reads "unknown". On a route with no line it does
// nothing.
func Ended(w http.ResponseWriter, r did.Result) {
	if s, ok := w.(*saidWriter); ok {
		s.said = &r
	}
}

// Lost says that the outcome of the work is not known (an internal failure: the change may have been stored and only
// its answer lost). What the handler already said it was about stays.
func Lost(w http.ResponseWriter) {
	if s, ok := w.(*saidWriter); ok {
		r := did.Result{}
		if s.said != nil {
			r = *s.said
		}
		r.Outcome = did.Unknown
		s.said = &r
	}
}

// Refuse answers a refusal found before any write, and says that nothing was changed.
func Refuse(w http.ResponseWriter, status int, reason string) {
	Ended(w, did.Result{Outcome: did.Refused})
	refuse(w, status, reason)
}

// acted runs the handler of a route with an act between its line and its result. Without the line the handler does
// not run. A handler that dies leaves no result.
func (h *handler) acted(w http.ResponseWriter, r *http.Request, p auth.Principal, route Route) {
	id, err := h.acts.Begin(r.Context(), Line{ActorID: p.AccountID, Via: p.Via, TokenID: p.TokenID, Act: string(route.Act), Place: route.Path})
	if err != nil {
		h.log.Error("the line of an act was not stored", "path", route.Path, "error", err.Error())
		refuse(w, http.StatusServiceUnavailable, "the record of who did what is not available; nothing was done")
		return
	}
	said := &saidWriter{ResponseWriter: w}
	route.Handle(said, r, p)
	if said.said == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), endTimeout)
	defer cancel()
	if err := h.acts.End(ctx, id, *said.said); err != nil {
		h.log.Error("the result of an act was not stored", "path", route.Path, "error", err.Error())
	}
}
