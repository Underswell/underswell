package runner

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"underswell/internal/vessel/hostinfo"
	"underswell/internal/vessel/wire"
)

// ErrPinMismatch is a hello answered by another server instance than the pinned one: discovery
// stops and the token is not sent to that connection again.
var ErrPinMismatch = errors.New("runner: the server instance id differs from the pinned one")

func (r *Runner) helloMessage() wire.Hello {
	r.tools = r.Cfg.ProbeTools()
	free, err := hostinfo.AvailableBytes(r.Cfg.StateDir())
	if err != nil {
		free = 0
	}
	return wire.Hello{Protocol: wire.Protocol, RunnerVersion: r.Info.Version, BuildCommit: r.Info.Commit,
		BinarySHA256: r.Info.BinarySHA256, OS: runtime.GOOS, Arch: runtime.GOARCH, Kernel: hostinfo.Kernel(),
		Name: r.Cfg.Name, Tools: r.tools, FreeDiskBytes: free}
}

// hello says hello once and checks the protocol and the pinned server instance id (pinning it at the
// first hello); it records the token expiry.
func (r *Runner) hello(ctx context.Context) (wire.HelloReply, error) {
	rep, err := r.Client.Hello(ctx, r.helloMessage())
	if err != nil {
		return rep, err
	}
	k, err := r.Cfg.LoadConn()
	switch {
	case err != nil:
		return rep, err
	case rep.Protocol != wire.Protocol:
		return rep, fmt.Errorf("runner: the server speaks protocol %d", rep.Protocol)
	case k.ServerInstanceID != "" && k.ServerInstanceID != rep.ServerInstanceID:
		r.Client.Stop()
		r.logf("PINNED SERVER INSTANCE MISMATCH: pinned %s, answered %s; the token is not sent again", k.ServerInstanceID, rep.ServerInstanceID)
		return rep, ErrPinMismatch
	}
	r.expiry = rep.TokenExpiry
	if rep.TokenExpiry.Sub(r.Now()) < 24*time.Hour {
		r.logf("warning: the runner token expires at %s; renew it", rep.TokenExpiry.UTC().Format(time.RFC3339))
	}
	return rep, r.Cfg.SaveConn(Conn{ServerURL: r.Cfg.ServerURL, RunnerID: rep.RunnerID, ServerInstanceID: rep.ServerInstanceID,
		Protocol: wire.Protocol, TokenExpiry: rep.TokenExpiry})
}
