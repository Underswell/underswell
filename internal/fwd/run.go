package fwd

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"
)

// Drain is how long open connections may finish after the stop signal. It stays under Docker's
// default stop wait of 10 seconds, so the container is never killed in the middle of it.
const Drain = 8 * time.Second

// Exit codes of the command.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// Run is the command: args are LISTEN and TARGET, log takes its few lines, and the end of ctx
// (SIGTERM or SIGINT in the binary) is the clean stop.
func Run(ctx context.Context, args []string, log io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(log, "usage: uw-fwd LISTEN TARGET")
		return ExitUsage
	}
	listen, target := args[0], args[1]
	if err := Check(listen, target); err != nil {
		fmt.Fprintln(log, "uw-fwd:", err)
		return ExitUsage
	}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		fmt.Fprintln(log, "uw-fwd:", err)
		return ExitFailure
	}
	fmt.Fprintln(log, "uw-fwd: listening on", l.Addr(), "for", target)
	if err := Serve(ctx, l, target, Drain); err != nil {
		fmt.Fprintln(log, "uw-fwd:", err)
		return ExitFailure
	}
	fmt.Fprintln(log, "uw-fwd: stopped")
	return ExitOK
}
