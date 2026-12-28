package main

import (
	"context"
	"io"

	"golang.org/x/sys/windows/svc"
)

// windowsServiceHandler is the native handler: it runs cmdRun on a context the stop request cancels.
type windowsServiceHandler struct {
	args []string
	log  io.Writer
}

// Execute reports StartPending, starts cmdRun in a goroutine and reports Running accepting stop and
// shutdown. On svc.Stop or svc.Shutdown it reports StopPending, cancels the cmdRun context and waits
// for cmdRun to return, so cleanup completes before the manager records the service as stopped.
func (h windowsServiceHandler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- cmdRun(h.args, h.log, ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-done:
			return h.exit(err, false)
		case c := <-requests:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending, WaitHint: serviceStopWaitHint}
				cancel()
				return h.exit(<-done, true)
			}
		}
	}
}
