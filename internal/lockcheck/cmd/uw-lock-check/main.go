// Command uw-lock-check is the engine lock check option A-i:
//
//	uw-lock-check --manifest <reviewed-drain-manifest>
//
// It prints host, port, database, key, the number of reads and FREE, HELD or REFUSED, and exits 0
// only on FREE. It reads pg_locks as uw_reader and takes no lock. The owner runs it as the
// underswell account.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"underswell/internal/lockcheck"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(lockcheck.Run(ctx, os.Args[1:], lockcheck.Real(), os.Stdout, os.Stderr))
}
