package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// writeTimeout bounds the write of one response (LAND-WT). The land request runs the whole landing inside its handler:
// the target read, the landing backup (the export and its check) and the land container, each under its own limit in
// internal/sandbox. At 30 s a large land (34.7 s) closed the connection while the land completed. Recorded limit: a
// slow client may hold a response this long on any route.
var writeTimeout = 5 * time.Minute

func serve(ctx context.Context, ln net.Listener, h http.Handler, log *slog.Logger) error {
	srv := &http.Server{Handler: machineBudget(h), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: writeTimeout, IdleTimeout: time.Minute}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	log.Info("listening", "addr", ln.Addr().String())
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeGrace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return err
	}
	log.Info("stopped")
	return nil
}
