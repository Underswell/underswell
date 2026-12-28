// Command uw-deliver is the delivery program of the simple installation. It is the entrypoint of a
// container with no network that mounts the project volume read-only and the registered folder: one
// delivery, or with --watch the composition's delivery service, which ends at the stop signal; see
// package deliver.
package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"underswell/internal/deliver"
)

func main() {
	syscall.Umask(0o022)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	pause := func(d time.Duration) bool {
		select {
		case <-stop:
			return false
		case <-time.After(d):
			return true
		}
	}
	os.Exit(deliver.Main(os.Args[1:], deliver.ContainerPaths, os.Getenv("PATH"), os.Stdout, os.Stderr, pause))
}
