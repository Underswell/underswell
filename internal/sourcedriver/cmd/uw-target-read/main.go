// Command uw-target-read is the trusted task-start target read. The engine runs it as the
// entrypoint of a single-use container of the sandbox image; see package sourcedriver.
package main

import (
	"os"
	"syscall"

	"underswell/internal/sourcedriver"
)

func main() {
	syscall.Umask(0o077)
	if sourcedriver.IsTreeMode(os.Args[1:]) {
		os.Exit(sourcedriver.TreeMain(os.Args[1:], sourcedriver.TargetReadPaths, os.Getenv("PATH"), os.Stdout, os.Stderr))
	}
	os.Exit(sourcedriver.ReadMain(os.Args[1:], sourcedriver.TargetReadPaths, os.Getenv("PATH"), os.Stdout, os.Stderr))
}
