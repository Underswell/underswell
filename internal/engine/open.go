package engine

// The open mode in the engine (cut 2): a task of an open product runs its containers from the project's own image,
// with nothing prepared and no start step. The first phase takes the project's newest image; a later phase takes
// the image that the phase before it recorded with its snapshot.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"underswell/internal/sandbox"
)

// OpenRuntime gives the open project's image and how a container of an image runs.
type OpenRuntime interface {
	Image(ctx context.Context) (string, error)
	Run(ctx context.Context, image string) (*sandbox.Open, error)
}

var errNoOpenProject = errors.New("this server has no open project; the task and its commits are kept: " +
	"open the project again with underswell project add --open FOLDER")

// openRequest makes req the request of an open sandbox.
func (e *Engine) openRequest(ctx context.Context, a *attempt, req *sandbox.Request) error {
	if e.cfg.Open == nil {
		return errNoOpenProject
	}
	image, err := e.openImage(ctx, a)
	if err != nil {
		return err
	}
	req.Image = image
	req.Open, err = e.cfg.Open.Run(ctx, image)
	return err
}

func (e *Engine) openImage(ctx context.Context, a *attempt) (string, error) {
	if a.from == "" {
		return e.cfg.Open.Image(ctx)
	}
	recs, err := e.settledLedger(ctx, a.from)
	if err != nil {
		return "", err
	}
	for _, r := range recs {
		var snap struct {
			Image string `json:"sandbox_image"`
		}
		if r.Kind == KindCandidateSnapshot && json.Unmarshal(r.Payload, &snap) == nil && snap.Image != "" {
			return snap.Image, nil
		}
	}
	return "", fmt.Errorf("attempt %s recorded no image for the next phase; its commit is kept: try the task again", a.from)
}

// runArgs is what a tool is told beside its argv; only a tool with EnvFor reads it.
func (a *attempt) runArgs() json.RawMessage {
	raw, _ := json.Marshal(struct {
		Step int    `json:"step"`
		Base string `json:"base"`
	}{a.step, a.task.base})
	return raw
}

// verifyTimeout caps the verification of an attempt whose product names its own.
func (e *Engine) verifyTimeout(a *attempt) time.Duration {
	return orDuration(a.prod.VerifyTimeout, e.cfg.VerifyTimeout)
}

// recoveryVerifyTimeout caps a verification made again at start, where the product is not yet known: on a server with
// an open project the longest of the set, else the engine's.
func (e *Engine) recoveryVerifyTimeout() time.Duration {
	d := e.cfg.VerifyTimeout
	if e.cfg.Open != nil {
		for _, p := range e.cfg.Products {
			d = max(d, p.VerifyTimeout)
		}
	}
	return d
}

// returning are the sandboxes of a server with an open project: once an attempt's containers are removed, the
// runtime takes back what it made for them (the project's network).
type returning struct {
	Sandboxes
	release func(context.Context)
}

func (r returning) Destroy(ctx context.Context, sb *sandbox.Sandbox) error {
	defer r.release(ctx)
	return r.Sandboxes.Destroy(ctx, sb)
}

func (r returning) DestroySnapshot(ctx context.Context, attemptID string) error {
	defer r.release(ctx)
	return r.Sandboxes.DestroySnapshot(ctx, attemptID)
}

// releasing is s, or returning with a runtime that has something to take back.
func releasing(s Sandboxes, o OpenRuntime) Sandboxes {
	if r, ok := o.(interface{ Release(context.Context) }); ok {
		return returning{s, r.Release}
	}
	return s
}

// startOpen is the verifier's part of the runtime: nil without one.
func startOpen(o OpenRuntime, e *sandbox.Engine) func(context.Context, string, string) (*sandbox.Sandbox, error) {
	if o == nil {
		return nil
	}
	return func(ctx context.Context, attemptID, image string) (*sandbox.Sandbox, error) {
		run, err := o.Run(ctx, image)
		if err != nil {
			return nil, err
		}
		return e.StartVerifierOpen(ctx, attemptID, image, run)
	}
}
