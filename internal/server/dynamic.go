package server

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"underswell/internal/engine"
	"underswell/internal/prep"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// coreImageID is the image id the daemon holds for the core image named by digest: the dynamic sandbox composes onto the
// id, never onto a name.
func coreImageID(ctx context.Context, docker sandbox.Docker, ref string) (string, error) {
	res, err := docker.Run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", ref)
	if err != nil || res.ExitCode != 0 {
		return "", fmt.Errorf("server: the core image is not on the daemon (docker image inspect failed)")
	}
	return strings.TrimSpace(res.Stdout), nil
}

// defaultImageID is the image id the daemon holds for the server's default image (--sandbox-image), whatever form names
// it: a tag, an image id, a short id or a reference by digest. Together with the core image's id it tells whether the
// default image IS the core image (B2a), also in --project-dir mode where any of those forms is accepted. A reference
// by digest the daemon does not hold yet is "" (it is told from the core image by its manifest digest, checkDynamic and
// the engine); any other form the daemon cannot resolve is refused: it cannot be told from the core image. Whatever the
// daemon answers must be an image id. For a mutable reference (a tag, a short id) this id is also the image the sandbox
// runs (engine.ExecutionImage), so a tag that names another image after the start changes neither the check nor the
// run.
func defaultImageID(ctx context.Context, docker sandbox.Docker, image string) (string, error) {
	res, err := docker.Run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", image)
	if err != nil || res.ExitCode != 0 {
		if sandbox.ImageByDigest(image) {
			return "", nil
		}
		return "", fmt.Errorf("server: --sandbox-image names no image the daemon holds (docker image inspect failed), so it cannot be told from the core image")
	}
	id := strings.TrimSpace(res.Stdout)
	if !engine.IsImageID(id) {
		return "", fmt.Errorf("server: the daemon answered no image id for --sandbox-image, so it cannot be told from the core image")
	}
	return id, nil
}

// checkDefaultIsNotCore refuses a default image that is the core image (same daemon id) unless the Go route is on: the core image has
// no Go or Rust toolchain. An error never quotes a value.
func checkDefaultIsNotCore(o Options, coreID, defaultID string) error {
	if defaultID != "" && defaultID == coreID && !o.DynamicGo {
		return fmt.Errorf("--sandbox-image naming the core image needs --dynamic-go: the core image has no Go or Rust toolchain")
	}
	return nil
}

// dynamicSandbox is the engine's Dynamic when the installation names the core image and the dependency proxy, and nil,
// the fixed sandbox image for every task, when it names neither. With reads the project exclusions and the reuse of a
// recorded preparation are wired to the settled reader.
func dynamicSandbox(ctx context.Context, o Options, checker sandbox.MountChecker, log io.Writer, reads *storage.SettledReader) (*engine.Dynamic, error) {
	return dynamicSandboxOn(ctx, sandbox.CLI{}, o, checker, log, reads)
}

// dynamicSandboxOn is dynamicSandbox over the given daemon client (the image ids of the core image and of the default image come from it).
func dynamicSandboxOn(ctx context.Context, docker sandbox.Docker, o Options, checker sandbox.MountChecker, log io.Writer, reads *storage.SettledReader) (*engine.Dynamic, error) {
	if o.CoreImage == "" {
		return nil, nil
	}
	policy, err := dynamicPolicy(o)
	if err != nil {
		return nil, err
	}
	id, err := coreImageID(ctx, docker, o.CoreImage)
	if err != nil {
		return nil, err
	}
	defID, err := defaultImageID(ctx, docker, o.SandboxImage)
	if err != nil {
		return nil, err
	}
	if err := checkDefaultIsNotCore(o, id, defID); err != nil {
		return nil, err
	}
	trees, err := sandbox.NewEngine(sandbox.CLI{}, checker, engine.ExecutionImage(o.SandboxImage, defID), log) // the tree reads run the image checked above, never the tag
	if err != nil {
		return nil, fmt.Errorf("server: the sandbox engine of the tree reads: %w", err)
	}
	dir, err := os.MkdirTemp("", "uw-tools-")
	if err != nil {
		return nil, err
	}
	opt := dynamicOptions(o, policy, id, dir, trees, log, reads)
	opt.DefaultID = defID // B2a: a default image of any form that is the core image's id is refused by the engine's continuation check
	return engine.NewDynamic(opt)
}

// dynamicDepsPorts are the lock ports of a dependency change (slice 5): made from the dynamic sandbox's own docker, its
// core image and its proxy, and the sandbox engine's lock-commit helper. A server with no dynamic sandbox has none: the
// zero ports.
func dynamicDepsPorts(o Options, dyn *engine.Dynamic, checker sandbox.MountChecker, log io.Writer) (engine.DepsLockPorts, error) {
	h, err := dynamicDepsHost(o, dyn, checker, log)
	if h == nil || err != nil {
		return engine.DepsLockPorts{}, err
	}
	return h.ports(), nil
}

// dynamicDepsHost is the host of those ports: nil without a dynamic sandbox.
func dynamicDepsHost(o Options, dyn *engine.Dynamic, checker sandbox.MountChecker, log io.Writer) (*depsHost, error) {
	if dyn == nil {
		return nil, nil
	}
	trees, err := sandbox.NewEngine(sandbox.CLI{}, checker, o.SandboxImage, log)
	if err != nil {
		return nil, fmt.Errorf("server: the sandbox engine of the lock commit: %w", err)
	}
	h := &depsHost{docker: dyn.Docker, commitOf: trees.LockCommit, core: dyn.CoreID, proxy: dyn.ProxyImage, project: o.ProjectName, instance: dyn.Instance,
		limits: dyn.Limits, timeout: dyn.Timeout, issued: map[string]bool{}}
	h.prepare = func(ctx context.Context, r prep.Run) (prep.Outcome, error) { return prep.Prepare(ctx, dyn.Docker, r) }
	return h, nil
}

// dynamicOptions are the engine's options of the dynamic sandbox: the settled reader gives the project exclusions
// and the recorded preparations (none when there is no reader).
func dynamicOptions(o Options, policy []byte, id, dir string, trees *sandbox.Engine, log io.Writer, reads *storage.SettledReader) engine.DynamicOptions {
	opt := engine.DynamicOptions{Policy: policy, CoreID: id, ProxyImage: o.DepsProxyImage, Instance: o.Instance, ToolsDir: dir, Sandboxes: trees, Log: log, Limits: o.Limits}
	if reads != nil {
		opt.Excluded, opt.Reuse = engine.ExcludedFrom(reads), engine.ReuseFrom(reads)
	}
	// --dynamic-go turns the Go route on; kept apart from the lines above so lanes merge cleanly.
	opt.Go = o.DynamicGo
	// A task that started on the fixed image is not continued on the core image.
	opt.CoreRef = o.CoreImage
	// A later phase reads the project its task named; kept apart from the lines above so lanes merge cleanly.
	if reads != nil {
		opt.ProjectOf = reads.TaskProject
	}
	return opt
}
