package verifier

import (
	"context"
	"fmt"

	"underswell/internal/sandbox"
)

// verifierFor is a Containers port that can start the verifier container with a product's /tmp; the production port,
// the sandbox engine, is one (pinned in internal/engine).
type verifierFor interface {
	StartVerifierFor(ctx context.Context, attemptID, image, toolTmp string) (*sandbox.Sandbox, error)
}

// startVerifier starts the verifier container with the product's /tmp. A product that names one needs a port that can
// give it: the re-run never runs under a smaller /tmp than the one its evidence records.
func startVerifier(ctx context.Context, c Containers, attemptID, image, toolTmp string) (*sandbox.Sandbox, error) {
	if toolTmp == "" {
		return c.StartVerifier(ctx, attemptID, image)
	}
	f, ok := c.(verifierFor)
	if !ok {
		return nil, fmt.Errorf("the containers port cannot start a verifier with the product's /tmp of %s", toolTmp)
	}
	return f.StartVerifierFor(ctx, attemptID, image, toolTmp)
}
