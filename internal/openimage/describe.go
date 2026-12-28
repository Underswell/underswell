package openimage

import (
	"context"
	"slices"
	"strings"
	"sync"
)

// describePart is how many images one docker command describes, and describeAtOnce how many such commands run at a
// time. The daemon describes the images of one command one after the other, and an image may take it 60 ms.
const (
	describePart   = 16
	describeAtOnce = 8
)

// describe is what docker prints for InspectArgs(ids), in the order of ids. The first part that fails ends the others.
func (d Docker) describe(ctx context.Context, ids []string) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	parts := slices.Collect(slices.Chunk(ids, describePart))
	outs, slots := make([]string, len(parts)), make(chan struct{}, describeAtOnce)
	var wait sync.WaitGroup
	for i, part := range parts {
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			out, err := d.run(ctx, nil, InspectArgs(part)...)
			if err != nil {
				cancel(err)
			}
			outs[i] = out
		})
	}
	wait.Wait()
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	return strings.Join(outs, "\n"), nil
}
