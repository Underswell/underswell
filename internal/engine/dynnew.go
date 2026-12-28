package engine

import (
	"context"
	"errors"
	"io"
	"regexp"
	"time"

	"underswell/internal/prep"
	"underswell/internal/sandbox"
	"underswell/internal/toolchain"
)

// DynamicOptions are what an installation gives its dynamic sandbox: the toolchain policy file's content, the approved
// core image's id and the tools proxy's image, the sandbox engine that runs the tree reads, a scratch directory for the
// tools step, and the ports that read the store.
type DynamicOptions struct {
	Policy             []byte
	CoreID, ProxyImage string
	Instance, ToolsDir string
	Sandboxes          treeRunner
	Excluded           Excluder
	ProjectOf          func(ctx context.Context, taskID string) (string, error)
	Reuse              Reuse
	Log                io.Writer
	Limits             sandbox.Limits
	PrepareTimeout     time.Duration
	// CoreRef is the core image by digest, as --core-image names it.
	CoreRef string
	// DefaultID is the id the daemon holds for the default image (--sandbox-image), "" when not resolved.
	DefaultID string
	// Go turns the Go and rust routes on (--dynamic-go).
	Go bool
}

var coreID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// NewDynamic builds the engine's Dynamic over the real ports: the parsed policy, the docker tree reader and the tools
// step. It refuses a policy that does not parse, a core image that is not an image id, a proxy image not named by digest
// and a missing scratch directory, so that a misconfigured installation does not start.
func NewDynamic(o DynamicOptions) (*Dynamic, error) {
	pol, err := toolchain.ParsePolicy(o.Policy)
	switch {
	case err != nil:
		return nil, err
	case !coreID.MatchString(o.CoreID):
		return nil, errors.New("engine: the core image is not an image id")
	case !sandbox.ImageByDigest(o.ProxyImage):
		return nil, errors.New("engine: the tools proxy image is not named by digest")
	case o.Sandboxes == nil || o.ToolsDir == "" || !sandbox.ValidInstance(o.Instance):
		return nil, errors.New("engine: the dynamic sandbox needs the sandbox engine, a scratch directory and an instance")
	}
	if o.Limits == (sandbox.Limits{}) {
		o.Limits = sandbox.DefaultLimits()
	}
	if o.PrepareTimeout == 0 {
		o.PrepareTimeout = 30 * time.Minute
	}
	docker := sandbox.CLI{}
	return &Dynamic{Policy: pol, CoreID: o.CoreID, ProxyImage: o.ProxyImage, Docker: docker, Trees: DockerTrees{Reader: o.Sandboxes, Instance: o.Instance},
		Tools: &prep.Tools{Docker: docker, ProxyImage: o.ProxyImage, CoreImage: o.CoreID, Dir: o.ToolsDir}, Excluded: o.Excluded, Reuse: o.Reuse, Log: o.Log, Instance: o.Instance,
		Limits: o.Limits, Timeout: o.PrepareTimeout, ProjectOf: o.ProjectOf, Go: o.Go, CoreRef: o.CoreRef, DefaultID: o.DefaultID}, nil
}
