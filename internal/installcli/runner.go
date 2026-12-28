package installcli

import (
	"context"
	"fmt"
	"strings"
)

// Cmd is one external command: a program, its arguments and the text it reads on stdin. No
// shell reads it: Args are passed as they are.
type Cmd struct {
	Name  string
	Args  []string
	Stdin string
	Env   []string // set for this command alone, over the runner's
}

// String is the command as one line, for messages.
func (c Cmd) String() string { return strings.Join(append([]string{c.Name}, c.Args...), " ") }

// Result is what a finished command left. A command that ran and exited non-zero is a Result,
// not an error.
type Result struct {
	Exit   int
	Stdout string
	Stderr string
}

// Runner runs external commands. An error means the command could not be run at all.
type Runner interface {
	// Run runs c to its end.
	Run(ctx context.Context, c Cmd) (Result, error)
	// Pipe runs from and to together, with the stdout of from as the stdin of to.
	Pipe(ctx context.Context, from, to Cmd) (Result, Result, error)
}

func docker(args ...string) Cmd { return Cmd{Name: "docker", Args: args} }

func git(args ...string) Cmd { return Cmd{Name: "git", Args: args} }

// must runs c and turns a failure to run it, or a non-zero exit, into an error that names what
// was being done and the command's last words.
func must(ctx context.Context, r Runner, what string, c Cmd) (Result, error) {
	res, err := r.Run(ctx, c)
	if err != nil {
		return res, fmt.Errorf("%s: %s could not be run: %w", what, c.Name, err)
	}
	if res.Exit != 0 {
		return res, fmt.Errorf("%s: %s exited %d: %s", what, c.Name, res.Exit, lastLine(res.Stderr))
	}
	return res, nil
}

// lastLine is the last line of text that says something: an empty line and the hint the docker
// client 29 ends a failed command with (Run 'docker run --help' for more information) are
// passed over (lane A rev1 proof, defect D2). A text that is only the hint is the hint.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), newline)
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		hint := strings.HasPrefix(line, "Run 'docker ") && strings.HasSuffix(line, " --help' for more information")
		if line != "" && !hint {
			return line
		}
	}
	return strings.TrimSpace(lines[len(lines)-1])
}
