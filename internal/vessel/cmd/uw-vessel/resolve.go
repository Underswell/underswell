package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"underswell/internal/vessel/runner"
)

func init() {
	commands["resolve"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdResolve(args, errOut)) }
}

// cmdResolve is the administrator's exit, run by uw-vessel-resolve@<instance>.service with
// uw-vessel.service stopped. The instance is confirm, accept-abandoned or server-lost.<connection>;
// the flags --accept-abandoned and --server-lost --connection <id> say the same by hand.
func cmdResolve(args []string, log io.Writer) error {
	fs := flag.NewFlagSet("resolve", flag.ContinueOnError)
	instance := fs.String("instance", "", "the resolve unit's instance")
	accept := fs.Bool("accept-abandoned", false, "clear a sealed result the server settled as abandoned")
	lost := fs.Bool("server-lost", false, "quarantine the slot of a connection whose server is gone")
	conn := fs.String("connection", "", "the connection id, with --server-lost")
	path := fs.String("config", DefaultConfig, "the runner configuration file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch name, arg, _ := strings.Cut(*instance, "."); {
	case *instance == "" || *instance == "confirm":
	case *instance == "accept-abandoned":
		*accept = true
	case name == "server-lost" && arg != "":
		*lost, *conn = true, arg
	default:
		return fmt.Errorf("resolve: unknown instance %q", *instance)
	}
	cfg, err := runner.LoadConfig(*path)
	if err != nil {
		return err
	}
	r, err := open(cfg, log)
	if err != nil {
		return err
	}
	defer r.Store.Close()
	r.CgroupProcs = proofCgroup(runner.ServiceProcs)
	if *lost {
		return r.ServerLost(context.Background(), *conn)
	}
	return r.Resolve(context.Background(), *accept)
}
