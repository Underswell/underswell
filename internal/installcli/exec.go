package installcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// ExecRunner is the real Runner: it starts the programs found on PATH, with this process's
// environment and then Env, whose entries win (Host puts DOCKER_HOST there when the account
// has not set it).
type ExecRunner struct{ Env []string }

// command is one program ready to start, with the runner's environment.
func (e ExecRunner) command(ctx context.Context, c Cmd) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	if len(e.Env)+len(c.Env) > 0 {
		cmd.Env = append(append(os.Environ(), e.Env...), c.Env...)
	}
	return cmd
}

// Run implements Runner.
func (e ExecRunner) Run(ctx context.Context, c Cmd) (Result, error) {
	var out, errOut bytes.Buffer
	cmd := e.command(ctx, c)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(c.Stdin), &out, &errOut
	return finished(cmd.Run(), &out, &errOut)
}

// Pipe implements Runner. The pipe is the kernel's: neither stream passes through this process.
func (e ExecRunner) Pipe(ctx context.Context, from, to Cmd) (Result, Result, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return Result{}, Result{}, err
	}
	var fromErr, toOut, toErr bytes.Buffer
	a := e.command(ctx, from)
	a.Stdin, a.Stdout, a.Stderr = strings.NewReader(from.Stdin), w, &fromErr
	b := e.command(ctx, to)
	b.Stdin, b.Stdout, b.Stderr = r, &toOut, &toErr
	errA := a.Start()
	errB := errA
	if errA == nil {
		errB = b.Start()
	}
	r.Close()
	w.Close()
	if errA != nil {
		return Result{}, Result{}, errA
	}
	if errB != nil {
		a.Wait()
		return Result{}, Result{}, errB
	}
	resB, errB := finished(b.Wait(), &toOut, &toErr)
	resA, errA := finished(a.Wait(), &bytes.Buffer{}, &fromErr)
	return resA, resB, errors.Join(errA, errB)
}

// finished turns a command's end into a Result: a non-zero exit is data, anything else an error.
func finished(err error, out, errOut *bytes.Buffer) (Result, error) {
	res := Result{Stdout: out.String(), Stderr: errOut.String()}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		res.Exit = exit.ExitCode()
		// A broken pipe has the shell's number, as a container's program has it: seed and sync read it.
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() && status.Signal() == syscall.SIGPIPE {
			res.Exit = 128 + int(syscall.SIGPIPE)
		}
		return res, nil
	}
	return res, err
}
