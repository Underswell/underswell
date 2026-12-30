package toolserver

import (
	"errors"
	"fmt"
	"strings"

	"underswell/internal/writepaths"
)

// Command is the tool server's command line: serve or probe, the socket, and for serve the step's
// write paths the engine gave it (nil is the whole worktree).
type Command struct {
	Name   string
	Sock   string
	Writes []string
	Open   bool // serve the open tools on the project folder (openrun); write paths do not apply
	Work   bool // with Open, for a task: lay /work over the project first and have commit
	Desk   bool // serve the desk of a turn of Bosun (desk.go): two calls, no project
}

// ParseCommand reads `serve <sock> [--write=<path>]...` or `probe <sock>`. It fails closed: an
// unknown command or flag, a missing socket or a malformed --write is an error, and the server does
// not start.
func ParseCommand(args []string) (Command, error) {
	if len(args) < 2 {
		return Command{}, errors.New("usage: uw-toolserver serve <sock> [--write=<path>]... [--open [--work] | --desk] | probe <sock>")
	}
	c := Command{Name: args[0], Sock: args[1]}
	if c.Sock == "" || strings.HasPrefix(c.Sock, "-") {
		return Command{}, fmt.Errorf("%q is not a socket path", c.Sock)
	}
	switch c.Name {
	case "serve":
		if len(args) == 3 && args[2] == "--open" {
			c.Open = true
			return c, nil
		}
		if len(args) == 4 && args[2] == "--open" && args[3] == "--work" {
			c.Open, c.Work = true, true
			return c, nil
		}
		if len(args) == 3 && args[2] == "--desk" {
			c.Desk = true
			return c, nil
		}
		w, err := writepaths.Parse(args[2:])
		if err != nil {
			return Command{}, err
		}
		c.Writes = w
	case "probe":
		if len(args) != 2 {
			return Command{}, fmt.Errorf("probe takes only a socket, not %q", args[2:])
		}
	default:
		return Command{}, fmt.Errorf("unknown command %q", c.Name)
	}
	return c, nil
}
