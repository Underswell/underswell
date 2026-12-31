package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/api"
	"underswell/internal/authweb"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
	"underswell/internal/vessel/jobs"
	"underswell/internal/vessel/listener"
	"underswell/internal/vessel/runnertoken"
	"underswell/internal/vessel/wire"
)

// startVessel starts the UW Vessel runner listener when --vessel-listen is set: its own loopback
// listener, handler and http.Server, the runner token check on uw_auth and the store on uw_engine.
// It stops with ctx; the returned wait blocks until it has.
func startVessel(ctx context.Context, o Options, engine, authPool *pgxpool.Pool, contacts *listener.Contacts, log *slog.Logger) (func(), error) {
	if o.VesselListen == "" {
		return func() {}, nil
	}
	if o.VesselListen == o.Listen {
		return nil, errors.New("--vessel-listen must differ from --listen")
	}
	ln, err := authweb.Listen(o.VesselListen)
	if err != nil {
		return nil, err
	}
	tokens, err := runnertoken.New(storage.NewAuthStore(authPool))
	var h http.Handler
	if err == nil {
		h, err = listener.New(listener.Config{Store: storage.NewVesselStore(engine), Tokens: tokens, Host: ln.Addr().String(), Log: log, Contacts: contacts})
	}
	if err != nil {
		ln.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := listener.Serve(ctx, ln, h); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("vessel listener stopped", "error", err.Error())
		}
	}()
	log.Info("vessel listener", "addr", ln.Addr().String())
	return func() { <-done }, nil
}

// newWithVessel is New with the UW Vessel routes of the Core API, over the job service and the contact board, and the
// package-source and image trust routes (settingsFor, SW1) first; no settings serves none.
func newWithVessel(settings []authweb.Route, c Config, vessel api.VesselJobs, contacts *listener.Contacts) (http.Handler, error) {
	return newHandler(c, append(settings, api.VesselRoutesOver(vessel, c.Reads, vesselBoard(contacts), c.Log)...))
}

// newServed is the server as Run composes it: newWithVessel with the settings routes over the uw_auth store, the
// credential files in dir and the password check of the auth service of c, and the check route over checker (none
// when it is nil). Run and the checks of the composition both call it.
func newServed(store settingsStore, dir string, c Config, vessel api.VesselJobs, contacts *listener.Contacts, checker api.SourceChecker) (http.Handler, error) {
	return newWithVessel(append(settingsFor(store, dir, c.Auth, c.Log), append(checkRoutes(checker, c.Log), api.HistoryRoutes(store, c.Log)...)...), c, vessel, contacts)
}

// vesselJobs is the UW Vessel job service: the store on uw_engine, the settled phases on uw_reader,
// the candidate archive in a single-use container from the sandbox image, and the products' remote
// jobs.
func vesselJobs(o Options, engine *pgxpool.Pool, reads *storage.ReaderDB, check sandbox.MountChecker, ps product.Set) (*jobs.Service, error) {
	remotes := map[string]*product.Remote{}
	for _, p := range ps {
		if p.Remote != nil {
			remotes[p.Name] = p.Remote
		}
	}
	archiver := sandbox.CandidateArchiver{Docker: sandbox.CLI{}, Check: check, Image: o.SandboxImage, Instance: o.Instance, Cap: wire.MaxInputBytes}
	return jobs.New(jobs.Config{Store: storage.NewVesselStore(engine), Phases: reads.SettledReader(), Archiver: archiver, Remotes: remotes})
}
