package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// commitOf runs c, which must print one commit id.
func commitOf(ctx context.Context, r Runner, what string, c Cmd) (string, error) {
	res, err := r.Run(ctx, c)
	if err != nil {
		return "", fmt.Errorf("%s: %s could not be run: %w", what, c.Name, err)
	}
	commit := strings.TrimSpace(res.Stdout)
	if res.Exit != 0 || !commitPattern.MatchString(commit) {
		return "", fmt.Errorf("%s (exit %d): %s; nothing was changed", what, res.Exit, lastLine(res.Stderr))
	}
	return commit, nil
}

// noAttempt refuses while an attempt container exists on the installation's daemon, in any state,
// and when the read fails.
func noAttempt(ctx context.Context, env Env) error {
	r := env.Runner
	res, err := must(ctx, r, "read the attempt containers", attemptsCmd())
	if err != nil {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	if names := strings.Fields(res.Stdout); len(names) > 0 {
		return fmt.Errorf("a task is being worked on: attempt containers exist on this installation's daemon (%d, the first is %s); sync again when it has ended; nothing was changed", len(names), names[0])
	}
	jobs, err := jobsRunning(ctx, env)
	if err != nil {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	if len(jobs) > 0 {
		return fmt.Errorf("a project of the open mode is being got running (%s): sync again when it has ended; nothing was changed", strings.Join(jobs, ", "))
	}
	return nil
}

// strictlyAhead refuses everything but a strict fast-forward of the volume's branch, at
// theirs, to the folder's, at mine, and says what to run instead.
func strictlyAhead(ctx context.Context, r Runner, p recipe, theirs, mine string) error {
	branch := strings.TrimPrefix(p.project.Ref, "refs/heads/")
	if mine == theirs {
		return errors.New("nothing to bring: " + branch + " in Underswell is already at the folder's commit " + mine + "; nothing was changed")
	}
	ahead, err := r.Run(ctx, p.ancestorCmd(theirs, mine))
	switch {
	case err != nil:
		return fmt.Errorf("git could not be run: %w", err)
	case ahead.Exit == 0:
		return nil
	case ahead.Exit != 1:
		return errors.New("the folder does not hold the landed commit " + theirs + ": wait for its delivery or run underswell project deliver, then sync again; nothing was changed")
	}
	behind, err := r.Run(ctx, p.ancestorCmd(mine, theirs))
	switch {
	case err != nil:
		return fmt.Errorf("git could not be run: %w", err)
	case behind.Exit == 0:
		return errors.New("nothing to bring: " + branch + " in the folder is behind Underswell, which is at " + theirs + ": underswell status says what to run; nothing was changed")
	}
	return errors.New(branch + " in the folder and in Underswell have diverged, and sync only fast-forwards: merge the landed commits first (git -C " +
		shellWord(p.project.Folder) + " merge refs/underswell/" + branch + "), then sync again; nothing was changed")
}
