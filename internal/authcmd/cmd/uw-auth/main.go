// Command uw-auth is the one-time host command (built from internal/authcmd/cmd/uw-auth): `uw-auth first-account`
// creates the first account. See internal/authcmd.
package main

import (
	"context"
	"os"

	"underswell/internal/authcmd"
)

func main() {
	io := authcmd.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Env: os.Environ(), Chown: authcmd.ChownToUser, Exclusions: authcmd.DefaultExclusions}
	os.Exit(authcmd.Run(context.Background(), os.Args[1:], io, authcmd.DefaultOpener))
}
