// Command uw-setup is the owner's setup command: secrets, provision and migrate for the canary or
// production profile, run by the operator as the underswell account against 127.0.0.1:5434,
// database underswell. See internal/setupcmd.
package main

import (
	"context"
	"os"

	"underswell/internal/setupcmd"
)

func main() {
	os.Exit(setupcmd.Run(context.Background(), os.Args[1:], setupcmd.IO{Stdout: os.Stdout, Stderr: os.Stderr}, setupcmd.Installed()))
}
