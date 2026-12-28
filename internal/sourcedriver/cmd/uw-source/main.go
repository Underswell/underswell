// Command uw-source is the trusted source-preparation driver. The engine runs it as the entrypoint
// of a one-shot container of the sandbox image; see package sourcedriver.
package main

import (
	"os"
	"syscall"

	"underswell/internal/sourcedriver"
)

func main() {
	syscall.Umask(0o077)
	os.Exit(sourcedriver.Main(os.Args[1:], sourcedriver.ContainerPaths, os.Getenv("PATH"), os.Stdout, os.Stderr))
}
