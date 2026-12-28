package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// runSource runs the source container under SourcePreparationTimeout and records it, its report and
// the measured time. Past the limit it removes the container by its name through the one cleanup
// tool; any failure is the "source" step's, and the start's teardown removes the stopped container
// with the attempt's other objects.
func (e *Engine) runSource(ctx context.Context, p startPlan, sb *Sandbox) error {
	name := SourceSpec{AttemptID: p.spec.AttemptID}.ContainerName()
	limited, cancel := context.WithTimeout(ctx, SourcePreparationTimeout)
	defer cancel()
	run := e.sourceRun
	if run == nil {
		run = func(ctx context.Context, args []string) (Result, error) { return e.docker(ctx, nil, args...) }
	}
	began := time.Now()
	res, err := run(limited, p.source)
	sb.SourceElapsed = time.Since(began)
	found, unanswered := err == nil, error(nil)
	if err != nil {
		found, unanswered = e.createdByThisStart(ctx, "container", name, p.spec.AttemptID)
	}
	if found {
		sb.SourceContainer = name
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(limited.Err(), context.DeadlineExceeded) {
			stop, done := detached(ctx)
			defer done()
			if rerr := e.RemoveChecked(stop, p.spec.AttemptID, "rm", "--force", name); rerr != nil {
				err = fmt.Errorf("%w (and removing %s failed: %v)", err, name, rerr)
			}
			sb.SourceContainer = name
			return stepErrorf("source", fmt.Errorf("the preparation passed its %ds limit: %w", int(SourcePreparationTimeout/time.Second), err))
		}
		return stepErrorf("source", withUnanswered(err, unanswered))
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &sb.SourceReport); err != nil {
		return stepErrorf("source", fmt.Errorf("the driver's report is not readable: %w", err))
	}
	return nil
}
