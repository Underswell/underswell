package sandbox

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

// Result is what one docker command printed and how it ended. ExitCode is -1 when the
// command never ran.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Docker runs one `docker` command. It is the engine's only way to the Docker daemon;
// CLI is the real one and tests use a fake.
type Docker interface {
	Run(ctx context.Context, stdin io.Reader, args ...string) (Result, error)
	// RunCapped is Run for a command whose output is not trusted to be small: it keeps at
	// most cap bytes of each stream and counts the rest. A command that exits non-zero is a
	// result (ExitCode), not an error; the error is for a command that could not run or was
	// stopped by ctx.
	RunCapped(ctx context.Context, stdin io.Reader, cap int, args ...string) (Capped, error)
	// RunStreamed is RunCapped for a command whose stdout is streamed to stdout as it is written (the
	// export's bundle); only stderr is kept, at most cap bytes. StdoutTotal counts what was streamed.
	RunStreamed(ctx context.Context, stdout io.Writer, cap int, args ...string) (Capped, error)
}

// Capped is what RunCapped kept of a command's output and how it ended. Stdout and Stderr
// hold at most cap bytes each; the totals are what the command really wrote.
type Capped struct {
	Stdout, Stderr           []byte
	StdoutTotal, StderrTotal int64
	ExitCode                 int // -1 when the command never ran
}

// CLI runs the `docker` binary of the host (the rootless daemon of the engine's user).
type CLI struct{}

// Run executes `docker args...` and returns its output. A command that exits non-zero
// returns its Result and an error.
func (CLI) Run(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &stdout, &stderr
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.ExitCode = exit.ExitCode()
	default:
		res.ExitCode = -1
	}
	return res, err
}

// capWriter keeps the first limit bytes written to it and counts every byte.
type capWriter struct {
	limit int
	kept  bytes.Buffer
	total int64
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.total += int64(len(p))
	if room := w.limit - w.kept.Len(); room > 0 {
		w.kept.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// RunCapped executes `docker args...` keeping at most cap bytes of each stream. What it does
// not keep it counts and discards as it is written, so a command that prints without end
// costs no memory. A command that exits non-zero is a result; an error means it never ran or
// ctx stopped it.
func (CLI) RunCapped(ctx context.Context, stdin io.Reader, cap int, args ...string) (Capped, error) {
	stdout, stderr := &capWriter{limit: cap}, &capWriter{limit: cap}
	err := runDocker(ctx, stdin, stdout, stderr, args)
	return cappedResult(ctx, Capped{Stdout: stdout.kept.Bytes(), Stderr: stderr.kept.Bytes(), StdoutTotal: stdout.total, StderrTotal: stderr.total}, err)
}

// RunStreamed executes `docker args...` writing its stdout to stdout as it comes and keeping at
// most cap bytes of its stderr; it ends like RunCapped.
func (CLI) RunStreamed(ctx context.Context, stdout io.Writer, cap int, args ...string) (Capped, error) {
	counted, stderr := &countWriter{w: stdout}, &capWriter{limit: cap}
	err := runDocker(ctx, nil, counted, stderr, args)
	return cappedResult(ctx, Capped{Stderr: stderr.kept.Bytes(), StdoutTotal: counted.total, StderrTotal: stderr.total}, err)
}

// countWriter forwards every write and counts the bytes that went through.
type countWriter struct {
	w     io.Writer
	total int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.total += int64(n)
	return n, err
}

func runDocker(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args []string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.WaitDelay = 2 * time.Second
	return cmd.Run()
}

// cappedResult turns how the command ended into RunCapped's result: a non-zero exit is a result;
// an error means the command never ran or ctx stopped it.
func cappedResult(ctx context.Context, res Capped, err error) (Capped, error) {
	var exit *exec.ExitError
	switch {
	case err == nil:
	case ctx.Err() != nil:
		res.ExitCode = -1
		return res, ctx.Err()
	case errors.As(err, &exit):
		res.ExitCode = exit.ExitCode()
		return res, nil
	default:
		res.ExitCode = -1
		return res, err
	}
	return res, nil
}
