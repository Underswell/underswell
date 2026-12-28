// Command uw-land is the project writer. The engine runs it as the entrypoint of an engine-owned
// one-shot container of the sandbox image; see package sourcedriver.
package main

import (
	"os"
	"syscall"

	"underswell/internal/sourcedriver"
)

func main() {
	syscall.Umask(0o077)
	os.Exit(sourcedriver.LandMain(os.Args[1:], sourcedriver.LandContainerPaths, os.Getenv("PATH"), os.Stdout, os.Stderr))
}
