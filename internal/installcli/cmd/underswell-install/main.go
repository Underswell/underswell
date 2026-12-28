// Command underswell-install is the host command of the simple installation. A release ships it
// under the name "underswell"; the server executable keeps that name only inside the application
// image. See internal/installcli.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"underswell/internal/installcli"
	"underswell/products"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	std := installcli.IO{Stdout: os.Stdout, Stderr: os.Stderr}
	env := installcli.Host()
	env.Policy = products.ToolchainPolicy // the owner's file as this build embeds it (a composition root)
	os.Exit(installcli.Run(ctx, os.Args[1:], std, env))
}
