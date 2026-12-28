package installcli

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// isTerminal reports whether f is a terminal, the way uw-auth decides to ask a password
// without echo (internal/authcmd): the terminal settings can be read.
func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

// Attach runs c on this process's own stdin, stdout and stderr and answers its exit code. The
// streams are the files themselves: a terminal passes through untouched, and nothing the
// program reads or prints is held, copied or logged here. When ctx ends the program gets
// SIGTERM, not a kill, so a docker client that holds the terminal can give it back.
func (e ExecRunner) Attach(ctx context.Context, c Cmd) (int, error) {
	cmd := e.command(ctx, c)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// typedLines reads the user's lines from r; the end of the input, or of ctx, is the user leaving.
func typedLines(r io.Reader) func(context.Context) string {
	in := bufio.NewReader(r)
	return func(ctx context.Context) string {
		typed := make(chan string, 1)
		go func() {
			line, err := in.ReadString('\n')
			if err != nil {
				line = ""
			}
			typed <- strings.TrimSpace(line)
		}()
		select {
		case line := <-typed:
			return line
		case <-ctx.Done():
			return ""
		}
	}
}
