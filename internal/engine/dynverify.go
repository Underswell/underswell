package engine

import (
	"context"

	"underswell/internal/evidence"
	"underswell/internal/prep"
	"underswell/internal/sandbox"
	"underswell/internal/verifier"
)

// verifierStarter is the sandbox engine's verifier container with mounts (sandbox.Engine.StartVerifierDeps).
type verifierStarter interface {
	StartVerifierDeps(ctx context.Context, attemptID, image, toolTmp string, deps []sandbox.DepMount) (*sandbox.Sandbox, error)
}

// DepsCheck is the verifier's DepsChecker over docker: before a re-run, and before any mount that reads the volume, the
// recorded name is a generation of the attempt's own project (given by the verifier from the task's record), the exact volume
// carries the key, that project and this installation, and it holds the recorded content (prep.VerifyVolume, the engine's own
// check); then the verifier container starts with the mounts of the sandbox that was. An older or foreign history is refused,
// never mounted.
type DepsCheck struct {
	Docker   sandbox.Docker
	Limits   sandbox.Limits
	Instance string // the installation: its label is required of every volume mounted
	Starter  verifierStarter
	Go       bool // --dynamic-go: the server runs the Go route, so the verifier takes a product's ecosystem from product.EcosystemOf and guards its records
}

// GoRoute is verifier.RouteChecker: whether this server runs the Go route.
func (c DepsCheck) GoRoute() bool { return c.Go }

// Guard is verifier.RouteChecker: a record whose ecosystem is not prepared here, or whose build tool is not its
// ecosystem's, is refused by name before anything is mounted.
func (c DepsCheck) Guard(dep evidence.DependencyPreparation) error { return RecordRefusal(dep) }

// StartCheckedFor is verifier.DepsChecker; project is the attempt's task's, from the store.
func (c DepsCheck) StartCheckedFor(ctx context.Context, dep evidence.DependencyPreparation, project, attemptID, image, toolTmp string) (*sandbox.Sandbox, error) {
	if err := prep.VerifyVolume(ctx, c.Docker, dep, project, c.Instance, image, c.Limits); err != nil {
		return nil, err
	}
	return c.Starter.StartVerifierDeps(ctx, attemptID, image, toolTmp, prep.DepMountsOf(dep))
}

// DepsCheckerOn is the verifier's checker for this installation, starting containers on s: nil when it has no dynamic
// sandbox.
func (d *Dynamic) DepsCheckerOn(s verifierStarter) verifier.DepsChecker {
	if d == nil {
		return nil
	}
	return DepsCheck{Docker: d.Docker, Limits: d.Limits, Instance: d.Instance, Starter: s, Go: d.Go}
}
