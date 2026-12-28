// Command uw-vessel is the UW Vessel runner: one static binary for the runner host with the
// subcommands run, preflight, status, drain, resolve, credential new and version. The release
// target stamps version and commit with ldflags (version.go).
package main

import (
	"fmt"
	"io"
	"os"
	"sort"
)

// Stamped by the release target: -X main.version=<version> -X main.commit=<Code commit>.
var (
	version = "dev"
	commit  = "unknown"
)

// DefaultConfig is the configuration the units name.
const DefaultConfig = "/etc/uw-vessel/runner-config.json"

// commands are the subcommands; each file registers its own.
var commands = map[string]func(args []string, out, errOut io.Writer) int{}

func main() { os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr)) }

func dispatch(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || commands[args[0]] == nil {
		var names []string
		for n := range commands {
			names = append(names, n)
		}
		sort.Strings(names)
		fmt.Fprintln(errOut, "usage: uw-vessel <subcommand> [--config path]; subcommands:", names)
		return 2
	}
	return commands[args[0]](args[1:], out, errOut)
}

// fail prints err and gives the exit code of a subcommand.
func fail(errOut io.Writer, err error) int {
	if err != nil {
		fmt.Fprintln(errOut, "uw-vessel:", err)
		return 1
	}
	return 0
}
