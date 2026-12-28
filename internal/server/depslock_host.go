package server

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"

	"underswell/internal/prep"
	"underswell/internal/sandbox"
)

// The lock ports of a server (slice 5): the engine reaches the lock run and the lock-commit helper only through
// engine.DepsLockPorts. A server with the dynamic sandbox makes them here from the sandbox's own pieces; a server
// without it sets none, and the engine refuses a dependency change at create, by name (engine/depslock_create.go).

// depsContainer is a container the ports may stop and start: a plain Underswell name, never an option.
var depsContainer = regexp.MustCompile("^uw-[a-z0-9][a-z0-9-]{3,62}$")

// depsHost is what the ports run on: the docker of the dynamic sandbox, the sandbox engine's lock-commit helper (with the core image), and
// the preparation run (the real one unless a proof swaps it). issued holds the lock volumes this host made: only they are ever committed
// from or removed.
type depsHost struct {
	docker   sandbox.Docker
	commitOf func(ctx context.Context, attempt, volume, image string, in sandbox.LockInput) (sandbox.LockResult, error)
	prepare  func(ctx context.Context, r prep.Run) (prep.Outcome, error)
	core     string
	proxy    string
	project  string
	instance string
	limits   sandbox.Limits
	timeout  time.Duration

	mu     sync.Mutex
	issued map[string]bool
}

// short is s cut to 80 bytes, so that a refusal never repeats a large value of the agent's file.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

func (h *depsHost) stop(ctx context.Context, name string) error {
	return h.container(ctx, name, "stop", "--time=10")
}

func (h *depsHost) start(ctx context.Context, name string) error {
	return h.container(ctx, name, "start")
}

func (h *depsHost) container(ctx context.Context, name string, verb ...string) error {
	if !depsContainer.MatchString(name) {
		return fmt.Errorf("server: docker %s of %q: not an Underswell container name", verb[0], short(name))
	}
	if _, err := h.docker.Run(ctx, nil, append(verb, name)...); err != nil {
		return fmt.Errorf("server: docker %s %s failed: %w", verb[0], name, err)
	}
	return nil
}
