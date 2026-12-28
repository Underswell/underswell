package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"underswell/internal/api"
	"underswell/internal/machines"
	"underswell/internal/openimage"
)

// machinesDir is where the application container mounts the uw-machines volume (installcli's machinesDir).
const machinesDir = "/srv/underswell/.config/underswell/machines"

// consoleMachines is what the console does with the machines. The helper is the open mode's base image, made at the
// first use.
func consoleMachines(o Options, log *slog.Logger) api.Machines {
	docker := openimage.Docker{}
	return &machines.Service{Store: &machines.Store{Dir: machinesDir}, Visit: docker.Enter, Projects: docker.Projects, Now: time.Now, Log: log,
		Prepare: func(ctx context.Context) error { return prepareHelper(ctx, docker, o.CoreImage) },
		Hold:    func(ctx context.Context) (func(), error) { return docker.Hold(ctx, o.CoreImage) },
		KeyCopies: func(ctx context.Context, address string, keep map[string][]openimage.Image) ([]string, bool, error) {
			return docker.KeyCopies(ctx, o.CoreImage, address, keep)
		}}
}

// buildLimit is how long the first build of the helper image may take.
var buildLimit = 10 * time.Minute

// prepareHelper makes the helper image; a request that ends does not end the build.
func prepareHelper(ctx context.Context, d openimage.Docker, core string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), buildLimit)
	defer cancel()
	return helperImage(ctx, d, core)
}

// helperImage builds or names the base image of core; an image by digest is given a local name first, as the
// install command does.
func helperImage(ctx context.Context, d openimage.Docker, core string) error {
	if core == "" {
		return errors.New("this server has no core image")
	}
	if name, digest, found := strings.Cut(core, "@"); found {
		local := name + ":" + strings.Replace(digest, ":", "-", 1)
		if err := openimage.Retag(func() error { _, err := d.Output(ctx, "tag", core, local); return err }); err != nil {
			return err
		}
		core = local
	}
	_, err := d.Base(ctx, core)
	return err
}

// visitWrite is the time to answer a request that may build the helper image, visit a machine and read the
// projects: each has its own limit and together they are longer than the server's writeTimeout.
var visitWrite = buildLimit + 5*time.Minute

// machineBudget gives the changes of the machines their own deadline for the reply. It stands before the guard,
// which passes no deadline control to a route.
func machineBudget(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/machines") {
			// An error leaves the server's deadline.
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(visitWrite))
		}
		h.ServeHTTP(w, r)
	})
}
