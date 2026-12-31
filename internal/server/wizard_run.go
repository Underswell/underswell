package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/storage"
	"underswell/internal/webui"
	"underswell/internal/wizard"
)

// wizardRoutes are the routes the wizard composition adds to the auth routes: the wizard's, who did what and the
// console v2 mount.
func wizardRoutes(accounts wizard.Accounts, history api.HistoryStore, state *wizard.State, log *slog.Logger) []authweb.Route {
	return append(append(wizard.Routes(accounts, state, log), api.HistoryRoutes(history, log)...), webui.Route())
}

// runWizard is the server with no project: it listens on loopback, connects the uw_auth login only and serves the
// sign-in routes, the wizard routes and the recorded console v2. It builds no engine, lander, sequencer or sandbox. A
// console bundle that is refused stops it: without the console there is no wizard page.
func runWizard(ctx context.Context, o Options, out io.Writer) error {
	ln, err := authweb.Listen(o.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	log := slog.New(slog.NewTextHandler(out, nil))
	bundle := consoleBundle(o, log)
	if bundle == nil {
		return errors.New("--wizard needs the console bundle, which is refused")
	}
	conn, err := o.conn(storage.RoleAuth, o.AuthPasswordFile)
	if err != nil {
		return err
	}
	pool, err := storage.Connect(ctx, conn, storage.SchemaName)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := storage.NewAuthStore(pool)
	svc, err := auth.New(auth.Config{Store: store, Key: auth.FileKey(o.TOTPKeyFile), Clock: time.Now})
	if err != nil {
		return err
	}
	desk, err := newMail(store, auth.FileKey(o.TOTPKeyFile), "http://"+ln.Addr().String(), log)
	if err != nil {
		return err
	}
	webui.Use(bundle) // before serving
	addr := ln.Addr().String()
	state, err := wizardStateOf(o)
	if err != nil {
		return err
	}
	h, err := authweb.NewHandler(authweb.Config{Service: svc, Mail: desk, AllowedHosts: []string{addr}, AllowedOrigins: []string{"http://" + addr},
		Log: log, Routes: wizardRoutes(svc, store, state, log), Acts: actsOf(pool)})
	if err != nil {
		return err
	}
	defer runMail(ctx, desk)()
	return serve(ctx, ln, h, log)
}

// wizardStateOf is the state the flags of --wizard give.
func wizardStateOf(o Options) (*wizard.State, error) {
	state := wizard.NewState(o.WizardCodeSHA256, o.WizardCodeExpires, o.WizardRefusal, time.Now)
	providers, err := wizard.ParseProviders(o.WizardProviders)
	if err != nil {
		return nil, err
	}
	state.Connected(providers)
	if o.WizardStart {
		state.PageOnly()
	}
	return state, nil
}
