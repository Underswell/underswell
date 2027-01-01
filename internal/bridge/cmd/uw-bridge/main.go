// Command uw-bridge is the MCP server Claude Code starts in the identity container. It
// serves MCP on stdio and relays tools/list and tools/call to the tool server on the unix
// socket given as its only argument.
package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"

	"underswell/internal/bridge"
	"underswell/internal/copilotrun"
)

// copilotToken is the file in the Copilot session volume; only the launcher reads it.
var copilotToken = "/session/copilot/token"

// candidate is the form of a token's file name: the serving one, or a login's candidate.
var candidate = regexp.MustCompile(`^token(\.[a-z0-9]{1,32})?$`)

// copilot is the mode "--copilot task|open|login <model>": it launches the Copilot CLI. A login
// may name the token's file, to check a candidate and never the serving token.
func copilot(args []string) int {
	token := copilotToken
	if len(args) == 3 {
		if args[0] != "login" || !candidate.MatchString(args[2]) {
			fmt.Fprintln(os.Stderr, "uw-bridge: not a login's token file")
			return 2
		}
		token = filepath.Join(filepath.Dir(copilotToken), args[2])
	}
	return copilotrun.Launcher{TokenPath: token, Program: "copilot", Otel: copilotrun.OtelPath, Usage: copilotrun.UsagePath,
		Proxy: os.Getenv("HTTPS_PROXY"), Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}.Run(args[0], args[1])
}

func main() {
	if (len(os.Args) == 4 || len(os.Args) == 5) && os.Args[1] == "--copilot" {
		os.Exit(copilot(os.Args[2:]))
	}
	openTools := len(os.Args) == 3 && os.Args[2] == "--open" // the run tool's list
	if len(os.Args) != 2 && !openTools {
		fmt.Fprintln(os.Stderr, "usage: uw-bridge <socket> [--open]")
		os.Exit(2)
	}
	sock := os.Args[1]
	err := bridge.RunFor(os.Stdin, os.Stdout, func() (net.Conn, error) { return net.Dial("unix", sock) }, openTools)
	if err != nil {
		fmt.Fprintln(os.Stderr, "uw-bridge:", err)
		os.Exit(1)
	}
}
