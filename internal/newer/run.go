package newer

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"time"
)

var current atomic.Pointer[looker]

// Current is what the last look found, nil for nothing. It never causes a look.
func Current() map[string]string {
	if l := current.Load(); l != nil {
		if found := l.found.Load(); found != nil {
			return *found
		}
	}
	return nil
}

// Start looks now and then once a day until ctx ends, without delaying its caller. A development
// build, or UNDERSWELL_NEW_VERSION=off, never looks.
func Start(ctx context.Context, log *slog.Logger) {
	start(ctx, latest, release, os.Getenv("UNDERSWELL_NEW_VERSION"), 24*time.Hour, log)
}

func start(ctx context.Context, url, running, setting string, every time.Duration, log *slog.Logger) {
	current.Store(nil)
	if running == "" || setting == "off" {
		return
	}
	l := newLooker(url, running, installLine(os.ReadFile), log)
	current.Store(l)
	go func() { // one goroutine: one look at a time
		tick := time.NewTicker(every)
		defer tick.Stop()
		for ctx.Err() == nil {
			l.look(ctx)
			select {
			case <-ctx.Done():
			case <-tick.C:
			}
		}
	}()
}
