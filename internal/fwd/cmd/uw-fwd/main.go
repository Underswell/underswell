// Command uw-fwd is the forwarder of the simple installation's network container: uw-fwd LISTEN
// TARGET. SIGTERM and SIGINT stop it cleanly. See internal/fwd.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"underswell/internal/fwd"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	os.Exit(fwd.Run(ctx, os.Args[1:], os.Stderr))
}
