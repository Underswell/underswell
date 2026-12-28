package runner

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// heartbeats reports progress every configured period until ctx ends. A cancel request or a server
// settlement (abandoned) calls stop once; a failed heartbeat marks contact lost and the job goes on.
func (r *Runner) heartbeats(ctx context.Context, x wire.Execution, step *atomic.Int32, stop func(abandoned bool)) {
	began := r.Now()
	logs := filepath.Join(r.Cfg.ExecDir(x.ExecutionID), "logs")
	t := time.NewTicker(time.Duration(r.Cfg.HeartbeatSeconds) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		n := int(step.Load())
		hb := wire.Heartbeat{Protocol: wire.Protocol, Phase: "running", Step: n, ElapsedSeconds: int(r.Now().Sub(began).Seconds()),
			StdoutBytes: size(executor.LogPath(logs, n, "stdout")), StderrBytes: size(executor.LogPath(logs, n, "stderr"))}
		rep, err := r.Client.Heartbeat(ctx, x.ExecutionID, hb)
		if err != nil {
			if record.ContactLost(r.Cfg.StateDir()).IsZero() {
				record.SetContactLost(r.Cfg.StateDir(), r.Now())
			}
			continue
		}
		record.SetContactLost(r.Cfg.StateDir(), time.Time{})
		if rep.CancelRequested || rep.Settled == wire.Abandoned {
			stop(rep.Settled == wire.Abandoned)
		}
	}
}

func size(p string) int64 {
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return info.Size()
}
