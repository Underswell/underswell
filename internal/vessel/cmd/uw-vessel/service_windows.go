package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"golang.org/x/sys/windows/svc"
)

// VINT-C4R9 approved Windows option A: the installer registers "<binary> service -config <file>"
// directly with the service control manager, under a fresh non-administrator service user. The
// service command runs the unchanged run command (cmdRun) inside the native svc.Run dispatcher.

// serviceName is handed to the dispatcher; a service in its own process is dispatched whatever its
// registered name is.
const serviceName = "uw-vessel"

// serviceStopWaitHint is how long, in milliseconds, the manager is told a stop may take: the runner
// finishes delivering before Run returns.
const serviceStopWaitHint = 30000

func init() {
	commands["service"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdService(args, errOut)) }
}

// cmdService runs cmdRun under the service control manager; args are the run flags (-config).
func cmdService(args []string, log io.Writer) error {
	under, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !under {
		return errors.New("service: not started by the service control manager; use run outside a service")
	}
	return svc.Run(serviceName, windowsServiceHandler{args: args, log: log})
}

// exit is the service exit code for cmdRun's result: 0 when it ended cleanly or by a requested stop,
// 1 (logged) for any other error.
func (h windowsServiceHandler) exit(err error, stopped bool) (bool, uint32) {
	if err == nil || (stopped && errors.Is(err, context.Canceled)) {
		return false, 0
	}
	fmt.Fprintln(h.log, "uw-vessel:", err)
	return false, 1
}
