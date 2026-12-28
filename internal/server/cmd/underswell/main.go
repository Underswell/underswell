// Command underswell is the one process of step 1: the auth routes, the thin API on a loopback listener and the engine,
// in one binary, built from internal/server/cmd/underswell. See internal/server. It is the one place that chooses the
// products the engine runs: the TDD set, the Planner and the Sounder.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"underswell/internal/server"
	"underswell/products/planner"
	"underswell/products/sounder"
	"underswell/products/tdd"
)

func main() {
	o, err := server.ParseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "underswell: %v\n", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, o, append(append(tdd.Products(), planner.Product()), sounder.Product()), os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "underswell: %v\n", err)
		os.Exit(1)
	}
}

// The open workflow joins the set only on a server with --open-project.
func init() {
	server.AddOpenProduct(tdd.OpenWorkflow())
	server.AddOpenProduct(planner.OpenProduct())
}
