package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The files an observer command starts from the prepared dependencies. A command that names the first runs its project's own
// runner; one that names both starts either.
const (
	vitestRunner  = "/node_modules/vitest/vitest.mjs"
	angularRunner = "/node_modules/@angular/cli/bin/ng.js"
)

// runnerLookTimeout bounds the look: at the deadline it is a failed look.
const runnerLookTimeout = 30 * time.Second

// runnerLook succeeds when one of its arguments is a file.
const runnerLook = "for f; do if [ -f $f ]; then exit 0; fi; done; exit 1"

var errNoRunner = errors.New("no Vitest at " + vitestRunner + " after the installation; add vitest as a development dependency and commit the lock file")

// checkRunner stops an attempt on prepared dependencies, before any model runs, when none of the files its observer
// command starts is installed. A dependency change is exempt: it may be the task that adds the runner.
func (e *Engine) checkRunner(ctx context.Context, a *attempt) error {
	if on, _ := depsMode(a); a.dyn == nil || on {
		return nil
	}
	var starts []string
	for _, tool := range a.prod.Tools {
		for _, file := range []string{vitestRunner, angularRunner} {
			if slices.Contains(tool.Argv, file) && !slices.Contains(starts, file) {
				starts = append(starts, file)
			}
		}
	}
	if !slices.Contains(starts, vitestRunner) {
		return nil
	}
	// The script exits 1 and says nothing when no file is there; anything else is no answer.
	argv := append([]string{"sh", "-c", runnerLook, "sh"}, starts...)
	look, cancel := context.WithTimeout(ctx, runnerLookTimeout)
	defer cancel()
	res, err := e.cfg.Sandboxes.Exec(look, a.sb, argv...)
	// Past its deadline, or cancelled, the look is no answer, whatever it says.
	if late := look.Err(); late != nil {
		return fmt.Errorf("engine: looking for the installed runner: %w", late)
	}
	switch {
	case err == nil:
		return nil
	case res.ExitCode == 1 && res.Stdout == "" && res.Stderr == "":
		return errNoRunner
	}
	return fmt.Errorf("engine: looking for the installed runner: %w", err)
}
