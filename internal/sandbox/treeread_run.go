package sandbox

import (
	"context"
	"errors"
	"fmt"

	"underswell/internal/sourcedriver"
)

// TreeReadRequest is what the engine asks one tree read for.
type TreeReadRequest struct {
	Instance, ProjectVolume, Base string
	Paths                         []string // nil lists the files
}

// ReadTree runs one single-use target-read container in tree mode under the target read's limit and gives its stdout, or
// a *TreeReadRefusal for a failure code; anything else is an error that never quotes the reader's output. The
// container is removed by its exact name whatever the outcome; the project volume is mounted read-only, never removed.
func (e *Engine) ReadTree(ctx context.Context, req TreeReadRequest) ([]byte, error) {
	newID := e.newReadID
	if newID == nil {
		newID = randomUUID
	}
	id, err := newID()
	if err != nil {
		return nil, fmt.Errorf("tree read: %w", err)
	}
	spec := TreeReadSpec{ReadID: id, Instance: req.Instance, Image: e.Image, ProjectVolume: req.ProjectVolume, Base: req.Base, Paths: req.Paths}
	args, err := TreeReadArgs(spec, e.Checker)
	if err != nil {
		return nil, fmt.Errorf("tree read: %w", err)
	}
	limit := e.readTimeout
	if limit == 0 {
		limit = TargetReadTimeout
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := e.requireFreeNames(limited, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		return nil, fmt.Errorf("tree read: %w", err)
	}
	out, runErr := e.Docker.RunCapped(limited, nil, sourcedriver.TreeReadCap, args...)
	timedOut := errors.Is(limited.Err(), context.DeadlineExceeded)
	cancel()
	rmErr := e.removeRead(ctx, id)
	data, err := treeResult(out, runErr, timedOut, limit)
	return data, errors.Join(err, rmErr)
}
