package listener

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"underswell/internal/vessel/wire"
)

// Refusal is every error answer's body.
type Refusal struct{ Error string }

func reply(w http.ResponseWriter, status int, v any) {
	b, err := wire.Encode(v)
	if err != nil {
		status, b = http.StatusInternalServerError, []byte("{}")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func refuse(w http.ResponseWriter, status int, reason string) {
	reply(w, status, Refusal{Error: reason})
}

// readBody reads at most limit bytes; a route with limit 0 takes no body.
func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max(limit, 1)))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge) || (limit == 0 && len(b) > 0):
		refuse(w, http.StatusRequestEntityTooLarge, "body too large for this route")
		return nil, false
	case err != nil:
		refuse(w, http.StatusBadRequest, "body cannot be read")
		return nil, false
	}
	return b, true
}

// Serve runs the listener's own http.Server (read 120 s, write 60 s) on ln until ctx ends.
func Serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: time.Minute}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	return srv.Shutdown(sctx)
}
