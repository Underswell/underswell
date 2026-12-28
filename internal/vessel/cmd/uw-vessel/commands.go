package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/signal"
	"syscall"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/record"
	"underswell/internal/vessel/runner"
)

func init() {
	commands["run"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdRun(args, errOut)) }
	commands["status"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdStatus(args, out)) }
	commands["drain"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdDrain(args, out)) }
}

// prepareServiceBoundary is the service containment setup run before claiming work.
// On Linux it makes the service a subreaper; platform startup files may replace it.
var prepareServiceBoundary = executor.BecomeSubreaper

// cmdRun is the service: until SIGTERM (systemctl stop, which then ends the whole cgroup).
// Unix callers pass no scm and the signal context stays rooted in context.Background(). The Windows
// service command passes the service control manager's cancellable context as scm[0], which then
// roots the same signal context, so a service stop ends Run exactly as SIGTERM does.
func cmdRun(args []string, log io.Writer, scm ...context.Context) error {
	cfg, err := load(flag.NewFlagSet("run", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if err := prepareServiceBoundary(); err != nil {
		return err
	}
	r, err := open(cfg, log)
	if err != nil {
		return err
	}
	defer r.Store.Close()
	if r.Hooks, err = proofHooks(cfg.StateDir()); err != nil {
		return err
	}
	r.CgroupProcs = proofCgroup("")
	base := context.Background()
	if len(scm) > 0 && scm[0] != nil {
		base = scm[0]
	}
	ctx, stop := signal.NotifyContext(base, syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	fmt.Fprintln(log, "uw-vessel", fullVersion(), "commit", commit, "starting on connection", cfg.ConnID)
	return r.Run(ctx)
}

// cmdStatus reads the slot read-only; it needs no credential and takes no lock.
func cmdStatus(args []string, out io.Writer) error {
	cfg, err := load(flag.NewFlagSet("status", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	return runner.Status(cfg.StateDir(), out)
}

func checkMountBeforeWrite(mount runner.Mount) error {
	return runner.CheckMount("/proc/self/mountinfo", mount)
}

// cmdDrain writes state/drain: the loop stops claiming and a running step finishes and is delivered.
func cmdDrain(args []string, out io.Writer) error {
	cfg, err := load(flag.NewFlagSet("drain", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if err := checkMountBeforeWrite(cfg.Mount); err != nil {
		return err
	}
	if err := record.SetDrain(cfg.StateDir()); err != nil {
		return err
	}
	fmt.Fprintln(out, "drain requested; uw-vessel status says drained when no step process runs")
	return nil
}
