package runner

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"underswell/internal/vessel/hostinfo"
	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// ownSlot refuses a slot that names another connection than the configured one.
func (r *Runner) ownSlot(st record.State) error {
	if st.ConnID != r.Cfg.ConnID {
		return fmt.Errorf("runner: the slot names connection %s, not %s", st.ConnID, r.Cfg.ConnID)
	}
	return nil
}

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

// hello says hello once, compares the reply with the turn's pin p, then the protocol, and pins the
// server instance at the first hello; it records the token expiry.
func (r *Runner) hello(ctx context.Context, p pin) (wire.HelloReply, error) {
	rep, err := r.ask(ctx, p, r.helloMessage())
	if err != nil {
		return rep, err
	}
	if rep.Protocol != wire.Protocol {
		return rep, fmt.Errorf("runner: the server speaks protocol %d", rep.Protocol)
	}
	r.expiry = rep.TokenExpiry
	if rep.TokenExpiry.Sub(r.Now()) < 24*time.Hour {
		r.logf("warning: the runner token expires at %s; renew it", rep.TokenExpiry.UTC().Format(time.RFC3339))
	}
	if err := r.unchanged(ctx, p); err != nil {
		return rep, err
	}
	return rep, r.Cfg.SaveConn(Conn{ServerURL: r.Cfg.ServerURL, RunnerID: rep.RunnerID, ServerInstanceID: rep.ServerInstanceID,
		Protocol: wire.Protocol, TokenExpiry: rep.TokenExpiry})
}
