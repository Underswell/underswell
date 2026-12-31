package server

import (
	"log/slog"

	"underswell/internal/api"
	"underswell/internal/authweb"
	"underswell/internal/imagetrust"
	"underswell/internal/pkgsource"
)

// Dynamic sandbox slice 2, plan SW1 (auth surface): the company package sources and the image trust settings in the
// server's route table. Every one of their routes is a signed-in person's browser session only, the guard of the
// Planner switch's flip: authweb refuses a bearer (the agent's included) and a request with no session before the
// handler, and the handler refuses a principal that is no person before it reads or writes. A credential write takes
// the password again (auth.Service.Reenter).

// sourceSecretsDir is where the application container mounts the uw-source-secrets volume, read-write: the
// credential files of the sources, one per source (installcli's sourcesDir, kept equal to it by the wiring checks).
const sourceSecretsDir = "/srv/underswell/.config/underswell/package-sources"

// settingsStore is the uw_auth store (storage.AuthStore) as the two services use it.
type settingsStore interface {
	pkgsource.Store
	imagetrust.Store
	api.HistoryStore
}

// settingsFor is the routes over the uw_auth store, with the credential files in the directory dir (the source-secrets
// volume, sourceSecretsDir, in the server).
func settingsFor(store settingsStore, dir string, reenter api.Reentry, log *slog.Logger) []authweb.Route {
	return settingsRoutes(store, pkgsource.Dir{Path: dir}, reenter, log)
}

// settingsRoutes are the package-source routes and then the image trust routes.
func settingsRoutes(store settingsStore, secrets pkgsource.Secrets, reenter api.Reentry, log *slog.Logger) []authweb.Route {
	sources := api.SourceRoutes(pkgsource.Service{Store: store, Secrets: secrets}, reenter, log)
	return append(sources, api.TrustRoutes(imagetrust.Service{Store: store}, reenter, log)...)
}
