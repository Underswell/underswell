package api

import (
	"context"
	"errors"
	"io"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// The owner's export request POST /api/decisions/{id}/export, with no body. It starts the engine's
// one-shot read-only export container (the existing uw-export, with uw-land's hardening), so it is
// a POST, behind the land route's guard exactly. The engine checks the decision and the landed
// binding and starts the stream only once the in-container exporter has checked the bundle header;
// this package never buffers or writes the bundle.

var (
	// ErrNotLanded: the decision has no settled "landed" result; nothing is exported.
	ErrNotLanded = errors.New("the decision has not landed")
	// ErrExportTargetMoved: the target ref is not at the landed commit (uw-export target-moved).
	ErrExportTargetMoved = errors.New("the target is not at the landed commit")
	// ErrExportHeaderMismatch: the bundle's header is not the landed binding (uw-export header-mismatch).
	ErrExportHeaderMismatch = errors.New("the bundle is not the landed binding")
)

// The success answer.
const (
	exportContentType  = "application/x-git-bundle"
	exportRefHeader    = "Underswell-Export-Ref"
	exportCommitHeader = "Underswell-Export-Commit"
)

// Exports is the engine's export request. Export calls start at most once, before the first byte,
// with the checked ref and commit, and writes the bundle to the writer start returns. Before start
// it refuses with storage.ErrNoDecision, ErrNotApproved, ErrLandingNotConfigured, ErrNotLanded,
// ErrExportTargetMoved or ErrExportHeaderMismatch; an error after start is a cut stream.
type Exports interface {
	Export(ctx context.Context, decisionID string, start func(ref, commit string) io.Writer) error
}

// export serves POST /api/decisions/{id}/export.
func (h *handler) export(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	id := r.PathValue("id")
	tell(w, did.Refused, did.DecisionThing, id)
	if !uuid.MatchString(id) {
		refuse(w, http.StatusNotFound, "unknown decision")
		return
	}
	if body, err := io.ReadAll(r.Body); err != nil || len(body) != 0 {
		refuse(w, http.StatusBadRequest, "an export request takes no body")
		return
	}
	started := false
	err := h.exports.Export(r.Context(), id, func(ref, commit string) io.Writer {
		started = true
		w.Header().Set("Content-Type", exportContentType)
		w.Header().Set(exportRefHeader, ref)
		w.Header().Set(exportCommitHeader, commit)
		w.WriteHeader(http.StatusOK)
		f := flushWriter{w: w, rc: http.NewResponseController(w)}
		// The checked identity goes out with the status. If it cannot, the export ends as interrupted
		// before any bundle byte is written.
		if err := f.rc.Flush(); err != nil {
			return failedStream{err: err}
		}
		return f
	})
	switch {
	case started && err != nil:
		h.log.Error("export interrupted", "decision", id, "error", err)
		panic(http.ErrAbortHandler) // No final chunk
	case started:
		tell(w, did.Done, did.DecisionThing, id)
	case errors.Is(err, storage.ErrNoDecision):
		refuse(w, http.StatusNotFound, "unknown decision")
	case errors.Is(err, ErrNotApproved):
		refuse(w, http.StatusConflict, ErrNotApproved.Error())
	case errors.Is(err, ErrLandingNotConfigured):
		refuse(w, http.StatusConflict, ErrLandingNotConfigured.Error())
	case errors.Is(err, ErrNotLanded):
		refuse(w, http.StatusConflict, ErrNotLanded.Error())
	case errors.Is(err, ErrExportTargetMoved):
		refuse(w, http.StatusConflict, ErrExportTargetMoved.Error())
	case errors.Is(err, ErrExportHeaderMismatch):
		refuse(w, http.StatusConflict, ErrExportHeaderMismatch.Error())
	case err != nil:
		tell(w, did.Unknown, did.DecisionThing, id)
		h.internal(w, "export", err)
	default:
		tell(w, did.Unknown, did.DecisionThing, id)
		h.internal(w, "export", errors.New("the engine ended the export without a bundle"))
	}
}

// failedStream refuses every byte with the error of the failed first flush.
type failedStream struct{ err error }

func (s failedStream) Write([]byte) (int, error) { return 0, s.err }

// flushWriter streams: each write reaches the client at once, so nothing of the bundle is held in
// the server.
type flushWriter struct {
	w  io.Writer
	rc *http.ResponseController
}

func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		return n, err
	}
	return n, f.rc.Flush()
}
