package verifier

import (
	"context"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// DepsChecker is the dynamic sandbox's side of a re-run: it checks that the preparation an attempt recorded is still
// the volume's content, then starts the verifier container with the read-only mounts the attempt's sandbox had. Nil
// means the installation has no dynamic sandbox: an attempt that recorded a preparation is then refused.
type DepsChecker interface {
	StartCheckedFor(ctx context.Context, dep evidence.DependencyPreparation, project, attemptID, image, toolTmp string) (*sandbox.Sandbox, error)
}

// RouteChecker is what a DepsChecker adds when its server runs the Go route (--dynamic-go): GoRoute says so, and Guard
// refuses a recorded preparation whose ecosystem and build tool do not go together. A checker without it, or one that
// says no, leaves the verifier exactly as it was before the flag.
type RouteChecker interface {
	GoRoute() bool
	Guard(dep evidence.DependencyPreparation) error
}

// ProjectReader gives the project of a stored task. It is how the verifier learns whose preparation an attempt may use: from
// the task's own record, never from the volume the attempt's entry names. storage.SettledReader is the real one.
type ProjectReader interface {
	TaskProject(ctx context.Context, taskID string) (string, error)
}
