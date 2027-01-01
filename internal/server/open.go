package server

// The open mode's runtime of a server with --open-project (cut 2): the project's newest image, and the flags of a
// container of it with this release's programs.

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"underswell/internal/api"
	"underswell/internal/engine"
	"underswell/internal/machines"
	"underswell/internal/openimage"
	"underswell/internal/openweb"
	"underswell/internal/product"
	"underswell/internal/sandbox"
)

type openProject struct {
	docker        openimage.Docker
	project, core string
}

// openProducts are the products of a server with an open project alone, named by the binary.
var openProducts product.Set

// AddOpenProduct names one of them.
func AddOpenProduct(p product.Product) { openProducts = append(openProducts, p) }

// withOpen is the binary's set; on a server with an open project an open product takes the place of the one of its
// name, or is added.
func withOpen(o Options, ps product.Set) product.Set {
	if o.OpenProject == "" {
		return ps
	}
	out := slices.Clone(ps)
	for _, p := range openProducts {
		if i := slices.IndexFunc(out, func(q product.Product) bool { return q.Name == p.Name }); i >= 0 {
			out[i] = p
		} else {
			out = append(out, p)
		}
	}
	return out
}

// openRuntime is nil without an open project, so that every other server is composed as before.
func openRuntime(o Options) engine.OpenRuntime {
	if o.OpenProject == "" {
		return nil
	}
	core := o.CoreImage
	if core == "" {
		core = o.SandboxImage
	}
	docker := openimage.Docker{Say: func(line string) { slog.Info(strings.TrimSpace(line), "open project", o.OpenProject) }}
	return openProject{docker: docker, project: o.OpenProject, core: core}
}

func (p openProject) Image(ctx context.Context) (string, error) {
	image, err := p.docker.Newest(ctx, p.project)
	return image.ID, err
}

func (p openProject) Run(ctx context.Context, image string) (*sandbox.Open, error) {
	bin, err := p.docker.Bin(ctx, p.core)
	if err != nil {
		return nil, err
	}
	args, after, err := p.docker.TaskArgs(ctx, image, openimage.Limits{})
	if err != nil {
		return nil, err
	}
	return &sandbox.Open{Args: args, Bin: bin, After: after}, nil
}

// Release gives the project's network back when no container is on it any more.
func (p openProject) Release(ctx context.Context) {
	openimage.DropNetwork(ctx, p.docker.Output, p.docker.NetworkName(p.project))
}

// openWeb is what the console does with the open projects: the job it starts is the command's, with this
// server's runtimes, model and limits. jobTemplate is what every job that the console starts takes from this
// server.
func jobTemplate(o Options) openimage.Job {
	template := openimage.Job{SecretsDir: filepath.Dir(o.ReaderPasswordFile), Model: o.Model, Runtime: o.Runtime.Name(),
		Identity: o.IdentityImage, Proxy: o.ProxyImage, SignedIn: o.SignedIn, CPUs: o.GivenCPUs, Memory: o.GivenMemory}
	for _, x := range o.Extras() {
		template.Extras = append(template.Extras, openimage.JobRuntime{Name: x.Runtime.Name(), Identity: x.IdentityImage, Proxy: x.ProxyImage})
	}
	return template
}

func openWeb(o Options, run context.Context, log *slog.Logger) api.OpenProjects {
	docker := openimage.Docker{}
	service := &openweb.Service{Docker: docker, Run: run, Job: openweb.Self(docker, jobTemplate(o)), Registered: o.OpenProject, Log: log,
		Machine: (&machines.Service{Store: &machines.Store{Dir: machinesDir}}).NameOf}
	go service.Resume(run)
	return service
}
