package sandbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ExecSpec is one command run in the live sandbox with an exact environment. It is how the engine
// runs a product's tools: the argv and the environment are the engine's own, never a tool request
// of the agent.
type ExecSpec struct {
	Argv    []string
	Env     []string      // the whole environment of the process: NAME=value entries, nothing else
	Timeout time.Duration // the command is killed when it passes
	Cap     int           // bytes kept of each of stdout and stderr
	// The open mode's judge alone: Inherit keeps the image's environment and adds Env; User is who runs it.
	Inherit bool
	User    string
}

// ExecResult is what ExecBounded kept of a command.
type ExecResult struct {
	Stdout, Stderr           []byte
	StdoutTotal, StderrTotal int64 // what the command wrote, kept or not
	ExitCode                 int
	TimedOut                 bool
	Duration                 time.Duration
}

var envEntry = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=[^\n\x00]*$`)

// ExecArgs are the `docker` arguments that run spec inside the sandbox container: its own
// user and its own flags (nothing is added or dropped), in the worktree. `env -i` empties the
// environment the container and its image carry, so the process sees exactly spec.Env.
func ExecArgs(sb *Sandbox, spec ExecSpec) ([]string, error) {
	if sb == nil || sb.Container == "" {
		return nil, errors.New("sandbox exec: the sandbox has no container")
	}
	if len(spec.Argv) == 0 || spec.Argv[0] == "" || strings.HasPrefix(spec.Argv[0], "-") || strings.Contains(spec.Argv[0], "=") {
		return nil, fmt.Errorf("sandbox exec: %q is not a command that env can run", spec.Argv)
	}
	seen := map[string]bool{}
	for _, kv := range spec.Env {
		if !envEntry.MatchString(kv) {
			return nil, fmt.Errorf("sandbox exec: %q is not a NAME=value environment entry", kv)
		}
		name, _, _ := strings.Cut(kv, "=")
		if seen[name] {
			return nil, fmt.Errorf("sandbox exec: environment variable %s is set twice", name)
		}
		seen[name] = true
	}
	if spec.Inherit { // the open mode's judge: the image's own environment with spec.Env added
		args := []string{"exec", "--workdir=" + WorkDir, "--user=" + spec.User}
		for _, kv := range spec.Env {
			args = append(args, "--env="+kv)
		}
		return join(args, []string{sb.Container}, spec.Argv), nil
	}
	args := []string{"exec", "--workdir=" + WorkDir}
	if sb.ExecUser != "" { // the open mode's container runs as root; the engine's own checks stay the worktree's owner
		args = append(args, "--user="+sb.ExecUser)
	}
	return join(args, []string{sb.Container, "env", "-i"}, spec.Env, spec.Argv), nil
}

// ExecBounded runs spec in the sandbox, keeping at most spec.Cap bytes of each stream and
// stopping it after spec.Timeout. `docker exec` leaves the process running when its client is
// killed, so a timeout kills the sandbox container (logged with its actor); the attempt is
// over by then and its teardown removes the container. A command that exits non-zero, or that
// timed out, is a result. An error means the command could not be run or the caller's own
// context ended.
func (e *Engine) ExecBounded(ctx context.Context, sb *Sandbox, spec ExecSpec) (ExecResult, error) {
	if spec.Timeout <= 0 || spec.Cap <= 0 {
		return ExecResult{}, errors.New("sandbox exec: a timeout and an output cap are required")
	}
	spec.Timeout = boundedTimeout(spec.Timeout)
	args, err := ExecArgs(sb, spec)
	if err != nil {
		return ExecResult{}, err
	}
	tctx, cancel := context.WithTimeout(ctx, spec.Timeout)
	defer cancel()
	start := time.Now()
	got, err := e.Docker.RunCapped(tctx, nil, spec.Cap, args...)
	res := ExecResult{Stdout: got.Stdout, Stderr: got.Stderr, StdoutTotal: got.StdoutTotal, StderrTotal: got.StderrTotal,
		ExitCode: got.ExitCode, Duration: time.Since(start)}
	switch {
	case ctx.Err() != nil:
		return res, fmt.Errorf("sandbox exec: %w", ctx.Err())
	case tctx.Err() != nil:
		res.TimedOut = true
		e.killForTimeout(ctx, sb, spec.Timeout)
		return res, nil
	case err != nil:
		return res, fmt.Errorf("sandbox exec: %w", err)
	}
	return res, nil
}

func (e *Engine) killForTimeout(ctx context.Context, sb *Sandbox, timeout time.Duration) {
	kctx, cancel := detached(ctx)
	defer cancel()
	fmt.Fprintf(e.Log, "kill (actor: %s, attempt %s, the command exceeded its timeout of %v): docker kill %s\n", e.Actor, sb.AttemptID, timeout, sb.Container)
	_, _ = e.Docker.Run(kctx, nil, "kill", sb.Container)
}
