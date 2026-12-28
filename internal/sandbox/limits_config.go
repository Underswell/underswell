package sandbox

import (
	"sync"
	"time"
)

// limitsNow are the configured limits, set once at the server's start.
var (
	limitsMu  sync.Mutex
	limitsNow = DefaultLimits()
)

// ToolLimits are the configured limits.
func ToolLimits() Limits {
	limitsMu.Lock()
	defer limitsMu.Unlock()
	return limitsNow
}

// Configure sets the limits, once at the server's start, after CheckLimits.
func Configure(l Limits) error {
	if err := CheckLimits(l); err != nil {
		return err
	}
	limitsMu.Lock()
	defer limitsMu.Unlock()
	limitsNow = l
	return nil
}

// boundedTimeout is t raised to the floor: ExecBounded runs every tool and start step with it.
func boundedTimeout(t time.Duration) time.Duration { return max(t, ToolLimits().ToolTimeout) }
