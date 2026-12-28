package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrReviewNotCollected is a collection that ended in no outcome of the collector command itself:
// the daemon, the container's creation or removal, the engine's own stop, or a death by a signal
// the collector did not send. Nothing is collected; the attempt stays pending and the next start
// collects it again.
var ErrReviewNotCollected = errors.New("the review was not collected")

// ReviewRequest is what the engine asks one collection for: the attempt and two commits from its
// own records.
type ReviewRequest struct {
	Instance string // the engine's --instance
	Attempt  string
	Base     string
	Final    string
}

// ReviewResult is a collection's final outcome: the complete diff, or why the review is incomplete,
// with a reason of a closed set that never quotes the output.
type ReviewResult struct {
	Complete bool
	Reason   string // "" when complete
	Diff     []byte // nil when incomplete
	Elapsed  time.Duration
}

// CollectReview runs one single-use review container and removes it by its exact name through the
// cleanup tool, whatever the outcome. Only the collector command's own outcome is a result;
// anything else is an ErrReviewNotCollected. The landing volume is mounted read-only and never
// removed here.
func (e *Engine) CollectReview(ctx context.Context, req ReviewRequest) (ReviewResult, error) {
	spec := ReviewSpec{Attempt: req.Attempt, Instance: req.Instance, Image: e.Image, Base: req.Base, Final: req.Final}
	args, err := ReviewArgs(spec, e.Checker)
	if err != nil {
		return ReviewResult{}, fmt.Errorf("%w: %v", ErrReviewNotCollected, err)
	}
	limit := e.reviewTimeout
	if limit == 0 {
		limit = ReviewTimeout
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	began := time.Now()
	if err := e.requireFreeNames(limited, []struct{ kind, name string }{{"container", spec.ContainerName()}}); err != nil {
		return ReviewResult{}, fmt.Errorf("%w: %v", ErrReviewNotCollected, err)
	}
	out, runErr := e.Docker.RunCapped(limited, nil, ReviewOutputCap, args...)
	elapsed := time.Since(began)
	// Only a run that the deadline itself ended is a timeout: RunCapped returned the limited context's
	// error and the caller's own context is still live. A run that returned its own exit code is
	// classified by that code, whatever the clock says now.
	timedOut := errors.Is(runErr, context.DeadlineExceeded) && ctx.Err() == nil
	cancel()
	rmErr := e.removeReview(ctx, req.Attempt)
	res, err := reviewOutcome(out, runErr, timedOut, limit, req.Base)
	if err == nil && rmErr != nil {
		err = fmt.Errorf("%w: removing the review container: %v", ErrReviewNotCollected, rmErr)
	}
	if err != nil {
		return ReviewResult{Elapsed: elapsed}, err
	}
	res.Elapsed = elapsed
	return res, nil
}

// reviewOutcome sorts one run under rule F1. Exit codes 1 to 124 and 128 are the command's (git's,
// or the script's own ReviewMissingBaseExit); 125 to 127 are the runtime's and above 128 a death by
// a signal, which the collector sends only through its own timeout.
func reviewOutcome(out Capped, runErr error, timedOut bool, limit time.Duration, base string) (ReviewResult, error) {
	incomplete := func(reason string) (ReviewResult, error) { return ReviewResult{Reason: reason}, nil }
	switch {
	case timedOut:
		return incomplete("timeout after " + limit.String())
	case runErr != nil:
		return ReviewResult{}, fmt.Errorf("%w: the container did not run: %v", ErrReviewNotCollected, runErr)
	case out.ExitCode >= 125 && out.ExitCode != 128 || out.ExitCode < 0:
		return ReviewResult{}, fmt.Errorf("%w: exit %d is not the collector command's own outcome", ErrReviewNotCollected, out.ExitCode)
	case out.StdoutTotal > ReviewOutputCap:
		return incomplete(fmt.Sprintf("diff over %d bytes", ReviewOutputCap))
	case out.StderrTotal > ReviewOutputCap:
		return incomplete(fmt.Sprintf("stderr over %d bytes", ReviewOutputCap))
	case out.ExitCode == ReviewMissingBaseExit:
		return incomplete("missing base " + base)
	case out.ExitCode != 0:
		return incomplete(fmt.Sprintf("git exit %d", out.ExitCode))
	}
	diff := out.Stdout
	if diff == nil {
		diff = []byte{}
	}
	return ReviewResult{Complete: true, Diff: diff}, nil
}

// removeReview removes one review container by its exact name, actor-logged, outside a context that
// may have ended.
func (e *Engine) removeReview(ctx context.Context, attempt string) error {
	name := "uw-" + attempt + "-review"
	if !IsReviewContainer(name) {
		return fmt.Errorf("%q is not a review container name", name)
	}
	stop, done := detached(ctx)
	defer done()
	args := []string{"rm", "--force", name}
	fmt.Fprintf(e.Log, "cleanup (actor: %s, review %s): docker %s\n", e.Actor, attempt, strings.Join(args, " "))
	_, err := e.Docker.Run(stop, nil, args...)
	return err
}

// RecoverReviews is the start-up recovery, so every container labelled uw.role=review-read whose
// uw.instance is this engine's and whose name is exactly a review container's is removed through
// the cleanup tool; every other one is reported, never removed. It returns the reported ones.
func (e *Engine) RecoverReviews(ctx context.Context, instance string) ([]string, error) {
	if !ValidInstance(instance) {
		return nil, fmt.Errorf("engine instance %q cannot scope a recovery", instance)
	}
	res, err := e.docker(ctx, nil, "ps", "--all", "--format", `{{.Names}} {{.Label "`+LabelInstance+`"}}`,
		"--filter=label=uw.role="+RoleReviewRead)
	if err != nil {
		return nil, fmt.Errorf("listing the review containers: %w", err)
	}
	var reported []string
	var failed []error
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		name, owner, _ := strings.Cut(line, " ")
		if owner != instance || !IsReviewContainer(name) {
			reported = append(reported, line)
			fmt.Fprintf(e.Log, "recover (actor: %s): review container %q of instance %q is not this engine's; not removed\n", e.Actor, name, owner)
			continue
		}
		attempt := strings.TrimSuffix(strings.TrimPrefix(name, "uw-"), "-review")
		if err := e.removeReview(ctx, attempt); err != nil {
			failed = append(failed, fmt.Errorf("remove %s: %w", name, err))
		}
	}
	return reported, errors.Join(failed...)
}
