package deliver

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
)

// hardened is the fixed Git prefix: no pager, no hook, no file system monitor, no automatic
// maintenance, no credential helper and no transport.
var hardened = []string{"--no-pager", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "gc.auto=0",
	"-c", "maintenance.auto=false", "-c", "credential.helper=", "-c", "protocol.allow=never"}

// repo is one repository: where its commands run and the arguments that follow the prefix.
type repo struct {
	ctx  context.Context
	git  string
	env  []string
	dir  string
	args []string
}

// answer is what a finished Git command left; a non-zero exit is data.
type answer struct {
	out  string
	exit int
	said string // the last line of its stderr
}

func (r repo) command(args ...string) *exec.Cmd {
	cmd := exec.CommandContext(r.ctx, r.git, append(append([]string{}, r.args...), args...)...)
	cmd.Env, cmd.Dir = r.env, r.dir
	return cmd
}

// run runs one Git command to its end with stdin as its input.
func (r repo) run(stdin string, args ...string) (answer, error) {
	var out, errOut bytes.Buffer
	cmd := r.command(args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errOut
	return finished(cmd.Run(), &out, &errOut)
}

func finished(err error, out, errOut *bytes.Buffer) (answer, error) {
	lines := strings.Split(strings.TrimSpace(errOut.String()), newline)
	a := answer{out: strings.TrimSpace(out.String()), said: strings.TrimSpace(lines[len(lines)-1])}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		a.exit = exit.ExitCode()
		return a, nil
	}
	return a, err
}
