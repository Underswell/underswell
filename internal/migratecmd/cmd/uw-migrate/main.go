// Command uw-migrate brings a database to the binary's last migration, as uw_owner, one step at a time
// (widened), and runs the read-only probes with --probe. Only the operator runs it against production;
// underswell upgrade runs it on a simple installation.
package main

import (
	"context"
	"os"

	"underswell/internal/migratecmd"
)

func main() {
	os.Exit(migratecmd.Run(context.Background(), os.Args[1:], migratecmd.IO{Stdout: os.Stdout, Stderr: os.Stderr}, migratecmd.Storage{}))
}
