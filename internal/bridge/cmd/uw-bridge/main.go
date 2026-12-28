// Command uw-bridge is the MCP server Claude Code starts in the identity container. It
// serves MCP on stdio and relays tools/list and tools/call to the tool server on the unix
// socket given as its only argument.
package main

import (
	"fmt"
	"net"
	"os"

	"underswell/internal/bridge"
)

func main() {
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
