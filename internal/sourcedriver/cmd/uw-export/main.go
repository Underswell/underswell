// Command uw-export is the in-container exporter. It runs as the entrypoint of a read-only one-shot
// container of the sandbox image with the project mounted read-only, and writes the bundle on
// stdout; see package sourcedriver.
package main

import (
	"os"
	"syscall"

	"underswell/internal/sourcedriver"
)

func main() {
	syscall.Umask(0o077)
	os.Exit(sourcedriver.ExportMain(os.Args[1:], sourcedriver.ExportContainerPaths, os.Getenv("PATH"), os.Stdout, os.Stderr))
}
